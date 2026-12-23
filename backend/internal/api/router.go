package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"leadecho/internal/api/handler"
	"leadecho/internal/api/middleware"
	"leadecho/internal/apikey"
	"leadecho/internal/attribution"
	"leadecho/internal/auth"
	"leadecho/internal/automation" // automations (P2 #17)
	"leadecho/internal/billing"
	"leadecho/internal/chat"
	"leadecho/internal/clientip"
	"leadecho/internal/competitors"
	"leadecho/internal/config"
	"leadecho/internal/crmsync"
	"leadecho/internal/crypto"
	"leadecho/internal/database"
	"leadecho/internal/demand"
	"leadecho/internal/digest" // digests (P1 #13)
	"leadecho/internal/engagers"
	"leadecho/internal/events/publishers"
	"leadecho/internal/kcadmin"
	"leadecho/internal/knowledge"
	"leadecho/internal/llm"
	"leadecho/internal/lobby"
	"leadecho/internal/mcp"
	"leadecho/internal/monitor"
	"leadecho/internal/mutes"                     // sources
	onboardingflow "leadecho/internal/onboarding" // onboarding v2
	"leadecho/internal/reply"
	"leadecho/internal/researcher"
	"leadecho/internal/tools"
)

func NewRouter(logger zerolog.Logger, db *pgxpool.Pool, redis *goredis.Client, cfg *config.Config, llmRouter *llm.Router, eventPublisher *publishers.Publisher, mon *monitor.Monitor, replyDrafter *reply.Drafter, kb *knowledge.Service, rs *researcher.Service) *chi.Mux {
	r := chi.NewRouter()

	// Global middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger(logger, cfg.TrustedProxyHops))
	r.Use(chimiddleware.Recoverer)
	r.Use(cors.Handler(middleware.CORSOptions(cfg.FrontendURL)))

	// Health checks (no auth)
	health := handler.NewHealthHandler(db, redis)
	r.Get("/healthz", health.Healthz)
	r.Get("/readyz", health.Readyz)

	// growth: agent index (no auth)
	r.Get("/llms.txt", handler.LLMSTxt)

	// sqlc queries instance
	queries := database.New(db)
	crm := crmsync.NewDispatcher(queries, crypto.DeriveKey(cfg.EncryptionKeyOrDefault()), logger)
	attrib := attribution.NewService(queries, logger, crm)

	// Public UTM redirect — outside /api/v1, no auth
	utmPublic := handler.NewUTMHandler(queries, attrib)
	r.Get("/r/{code}", utmPublic.RedirectUTM)

	// Public conversion webhook (secret auth in body), capped per IP and per workspace.
	convIPQuota := middleware.NewQuota(60, time.Minute)
	convWSQuota := middleware.NewQuota(120, time.Minute)
	if redis != nil {
		shared := auth.NewRedisCounter(redis)
		convIPQuota.Shared(shared, "conv_hook_ip")
		convWSQuota.Shared(shared, "conv_hook_ws")
	}
	convHook := handler.NewConversionWebhookHandler(queries, attrib, convWSQuota)
	r.With(middleware.KeyedQuota(convIPQuota, func(r *http.Request) string { return clientip.From(r, cfg.TrustedProxyHops) },
		"too many requests, try again shortly")).Post("/api/v1/hooks/conversion", convHook.RecordConversion)

	// billing: credits + Dodo Payments. The webhook is public; its signature is the auth.
	credits := billing.New(queries, cfg.CreditsEnforced())
	dodo := billing.NewDodo(billing.DodoConfig{
		APIKey: cfg.DodoAPIKey, BaseURL: cfg.DodoBaseURL(), ReturnURL: strings.TrimRight(cfg.FrontendURL, "/") + "/settings?tab=billing",
		Products: billing.Products{Solo: cfg.DodoProductSolo, Starter: cfg.DodoProductStarter, Pro: cfg.DodoProductPro, Topup: cfg.DodoProductTopup},
	})
	billingH := handler.NewBillingHandler(queries, credits,
		dodo, billing.NewService(queries, credits, billing.Products{Solo: cfg.DodoProductSolo, Starter: cfg.DodoProductStarter, Pro: cfg.DodoProductPro, Topup: cfg.DodoProductTopup}),
		cfg.DodoWebhookSecret, logger)
	r.Post("/api/v1/webhooks/dodo", billingH.Webhook)

	// mcp: agent tools behind workspace API keys — MCP server + public REST.
	// sources: one mute store shared by the API, MCP tools and the insert path.
	muteStore := mutes.NewStore(queries)
	if mon != nil && mon.Mutes() != nil {
		muteStore = mon.Mutes()
	}
	toolDeps := tools.Deps{Q: queries, CRM: crm, Mutes: muteStore, Credits: credits}
	if replyDrafter != nil { // avoid a typed-nil interface
		toolDeps.Drafter = replyDrafter
	}
	if mon != nil && mon.Treg().Enabled() { // avoid a typed-nil interface
		toolDeps.Research = mon.Treg()
	}
	agentTools := tools.New(toolDeps)
	var keyLimiter auth.Counter
	if redis != nil {
		keyLimiter = auth.NewRedisCounter(redis)
	}
	publicAPI := handler.NewPublicAPIHandler(agentTools, cfg.AppVersion)
	r.Get("/api/public/v1/probe", publicAPI.Probe)
	r.Group(func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(queries, keyLimiter, cfg.APIKeyRateLimitPerMin))
		mcpServer := &mcp.Server{Registry: agentTools, Version: cfg.AppVersion, Logger: logger, Auth: middleware.APIKeyPrincipal}
		r.Handle("/mcp", mcpServer)
		r.Handle("/api/mcp", mcpServer) // same server via the dashboard's existing /api/ proxy
		r.With(middleware.RequireScope(apikey.ScopeRead)).Get("/api/public/v1/mentions", publicAPI.Mentions)
		r.With(middleware.RequireScope(apikey.ScopeRead)).Get("/api/public/v1/leads", publicAPI.Leads)
		// Sign-ups from the customer's server, tied to a reply via utm_content / utm_code.
		r.With(middleware.RequireScope(apikey.ScopeWrite)).Post("/api/public/v1/conversions", convHook.RecordConversionAPI)
	})
	// end mcp

	// Per-workspace caps on endpoints that spend the operator's LLM / treg budget.
	llmQuota := middleware.NewQuota(30, time.Minute)
	engagerQuota := middleware.NewQuota(20, 24*time.Hour) // each pull is up to 2 paid treg calls + enrichment
	if redis != nil {
		shared := auth.NewRedisCounter(redis)
		llmQuota.Shared(shared, "llm")
		engagerQuota.Shared(shared, "engagers")
	}

	// API v1 routes
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/ping", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"message":"pong"}`))
		})

		sessionVersions, emailAuth := registerAuthRoutes(r, cfg, queries, redis, credits.StartTrial, logger)

		// Encryption key for BYOK API keys
		encKey := crypto.DeriveKey(cfg.EncryptionKeyOrDefault())

		// Extension handler (used in both JWT group and extension-key group below)
		ext := handler.NewExtensionHandler(queries, mon, crm)

		// Protected API routes
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(cfg.JWTSecret, sessionVersions))
			r.Use(middleware.ViewerReadOnly)

			// Team: members, invites, roles (changes are admin-only in the handler)
			team := handler.NewTeamHandler(queries, emailAuth, credits, logger)
			r.Get("/team", team.Get)
			r.Post("/team/invites", team.Invite)
			r.Delete("/team/invites/{id}", team.RevokeInvite)
			r.Patch("/team/members/{id}", team.SetRole)
			r.Delete("/team/members/{id}", team.Remove)

			// Mentions
			mentions := handler.NewMentionHandler(queries, rs)
			r.Get("/mentions", mentions.List)
			r.Get("/mentions/counts", mentions.Counts)
			r.Get("/mentions/tier-counts", mentions.TierCounts)
			r.Get("/mentions/queue-counts", mentions.QueueCounts)
			r.Get("/mentions/platform-counts", mentions.PlatformCounts)
			r.Get("/mentions/{id}", mentions.Get)
			r.Get("/mentions/{id}/person360", mentions.Person360)
			// Global search (people + posts) for the dashboard's search bar.
			r.Get("/search", handler.NewSearchHandler(queries).Search)
			r.Patch("/mentions/{id}/status", mentions.UpdateStatus)
			// scoring: 👍/👎 feedback → few-shot examples
			r.Post("/mentions/{id}/feedback", mentions.Feedback)

			// Profiles (Pain-Point Monitoring)
			profiles := handler.NewProfileHandler(queries, llmRouter)
			r.Get("/profiles", profiles.List)
			r.Get("/profiles/{id}", profiles.Get)
			r.Post("/profiles", profiles.Create)
			r.Put("/profiles/{id}", profiles.Update)
			r.Delete("/profiles/{id}", profiles.Delete)

			// AI (intent classification + reply drafting)
			aiHandler := handler.NewAIHandler(queries, llmRouter, replyDrafter, eventPublisher, cfg.StreamsEnabled && cfg.StreamsReplyDrafterConsumerEnabled)
			r.Post("/mentions/{id}/classify", aiHandler.Classify)
			r.Post("/mentions/{id}/draft-reply", aiHandler.DraftReply)

			// voice: response profiles (reply voice)
			responseProfiles := handler.NewResponseProfileHandler(queries)
			r.Get("/response-profiles", responseProfiles.List)
			r.Post("/response-profiles", responseProfiles.Create)
			r.Put("/response-profiles/{id}", responseProfiles.Update)
			r.Delete("/response-profiles/{id}", responseProfiles.Delete)
			r.Post("/response-profiles/{id}/default", responseProfiles.SetDefault)
			r.Get("/settings/drafts", responseProfiles.GetDraftSettings)
			r.Put("/settings/drafts", responseProfiles.PutDraftSettings)
			leadStrictness := handler.NewLeadStrictnessHandler(queries)
			r.Get("/settings/lead-strictness", leadStrictness.Get)
			r.Put("/settings/lead-strictness", leadStrictness.Put)

			// Leads
			leads := handler.NewLeadHandler(queries, crm)
			r.Get("/leads", leads.List)
			r.Get("/leads/counts", leads.Counts)
			r.Get("/leads/{id}", leads.Get)
			r.Post("/leads", leads.Create)
			r.Patch("/leads/{id}/stage", leads.UpdateStage)

			// Keywords
			keywords := handler.NewKeywordHandler(queries)
			keywords.SetCredits(credits)
			r.Get("/keywords", keywords.List)
			r.Get("/keywords/{id}", keywords.Get)
			r.Post("/keywords", keywords.Create)
			r.Put("/keywords/{id}", keywords.Update)
			r.Delete("/keywords/{id}", keywords.Delete)
			if llmRouter != nil {
				// Generate more keywords (Pro top-up) and the keyword judge's report.
				kj := handler.NewKeywordJudgeHandler(queries, credits, llmRouter)
				r.With(middleware.WorkspaceQuota(llmQuota)).Post("/keywords/suggest", kj.Suggest)
				r.Get("/keywords/review", kj.GetReview)
				r.With(middleware.WorkspaceQuota(llmQuota)).Post("/keywords/review", kj.RequestReview)
				r.Post("/keywords/review/decision", kj.Decide)
				r.Put("/scoring/rules", kj.SetRules)
			}

			// Replies
			replies := handler.NewReplyHandler(queries, eventPublisher, cfg.StreamsEnabled, cfg.FrontendURL)
			replies.SetSubredditRules(replyDrafter.SubredditRules()) // ban-safe
			r.Get("/mentions/{mentionId}/replies", replies.ListByMention)
			r.Post("/replies", replies.Create)
			r.Patch("/replies/{id}/content", replies.UpdateContent)
			r.Patch("/replies/{id}/status", replies.UpdateStatus)

			// Documents (Knowledge Base)
			docs := handler.NewDocumentHandler(queries, kb, logger)
			r.Get("/documents", docs.List)
			r.Get("/documents/{id}", docs.Get)
			r.Post("/documents", docs.Create)
			r.Put("/documents/{id}", docs.Update)
			r.Delete("/documents/{id}", docs.Delete)

			// Analytics
			analytics := handler.NewAnalyticsHandler(queries)
			r.Get("/analytics/overview", analytics.Overview)
			r.Get("/analytics/mentions-per-day", analytics.MentionsPerDay)
			r.Get("/analytics/mentions-per-platform", analytics.MentionsPerPlatform)
			r.Get("/analytics/mentions-per-intent", analytics.MentionsPerIntent)
			r.Get("/analytics/conversion-funnel", analytics.ConversionFunnel)
			r.Get("/analytics/top-keywords", analytics.TopKeywords)
			r.Get("/analytics/scoring-precision", analytics.ScoringPrecision)
			r.Get("/analytics/reply-attribution", analytics.ReplyAttribution)
			r.Get("/analytics/reply-style-attribution", analytics.ReplyStyleAttribution)
			r.Get("/analytics/reply-payoff", analytics.ReplyPayoff)

			// Human proposals (Discovery queue)
			proposals := handler.NewProposalHandler(queries)
			r.Get("/proposals", proposals.List)
			r.Get("/proposals/counts", proposals.Counts)
			r.Patch("/proposals/{id}/status", proposals.UpdateStatus)

			// Notifications (Slack/Discord webhooks)
			notifs := handler.NewNotificationHandler(queries, cfg.ResendAPIKey)
			r.Get("/notifications/webhooks", notifs.GetWebhookConfig)
			r.With(middleware.AdminOnly).Put("/notifications/webhooks", notifs.SaveWebhookConfig)
			r.With(middleware.AdminOnly).Post("/notifications/webhooks/test", notifs.TestWebhook)

			// Settings (BYOK API keys)
			settings := handler.NewSettingsHandler(queries, encKey)
			r.Get("/settings/api-keys", settings.GetAPIKeys)
			r.With(middleware.AdminOnly).Put("/settings/api-keys", settings.SaveAPIKey)
			r.With(middleware.AdminOnly).Delete("/settings/api-keys", settings.DeleteAPIKey)

			// digests (P1 #13): daily/weekly digest settings + HTML preview
			digests := handler.NewDigestHandler(digest.NewService(queries, llmRouter,
				cfg.ResendAPIKey, cfg.DigestFromEmail, cfg.FrontendURL, logger))
			r.Get("/settings/digests", digests.Get)
			r.Put("/settings/digests", digests.Put)
			r.Post("/settings/digests/preview", digests.Preview)

			// Outbound integrations (signed webhook, HubSpot, Attio)
			integrations := handler.NewIntegrationsHandler(queries, encKey)
			r.Get("/settings/integrations", integrations.Get)
			r.With(middleware.AdminOnly).Put("/settings/integrations", integrations.Save)
			r.With(middleware.AdminOnly).Post("/settings/integrations/test-webhook", integrations.TestWebhook)

			// LLM Router (BYOK provider keys, model routing, usage)
			llmHandler := handler.NewLLMHandler(llmRouter)
			r.Get("/llm/config", llmHandler.GetConfig)
			r.With(middleware.AdminOnly).Put("/llm/config", llmHandler.SaveConfig)
			r.With(middleware.AdminOnly).Put("/llm/providers/{provider}/key", llmHandler.SaveProviderKey)
			r.With(middleware.AdminOnly).Delete("/llm/providers/{provider}/key", llmHandler.DeleteProviderKey)
			r.With(middleware.AdminOnly).Post("/llm/providers/{provider}/verify", llmHandler.VerifyProvider)
			r.Get("/llm/usage", llmHandler.Usage)

			// treg feature: workspace data (treg) spend this month
			r.Get("/usage/data-spend", handler.NewDataSpendHandler(queries).Get)

			// enrich: LinkedIn engagers -> leads, tracked LinkedIn/X profiles
			var engScorer engagers.Scorer
			if rs != nil { // avoid a typed-nil interface
				engScorer = rs
			}
			engH := handler.NewEngagersHandler(engagers.NewImporter(queries, mon.Treg(), engScorer, logger), queries, crm)
			engH.Locked = credits.LockedPlatforms // billing: Solo has no LinkedIn
			r.With(middleware.WorkspaceQuota(engagerQuota)).Post("/linkedin/engagers", engH.Pull)
			r.Post("/linkedin/engagers/push", engH.Push)
			trackedH := handler.NewTrackedProfilesHandler(queries)
			r.Get("/tracked-profiles", trackedH.List)
			r.Post("/tracked-profiles", trackedH.Create)
			r.Delete("/tracked-profiles/{id}", trackedH.Delete)
			// end enrich

			// Chrome extension token management
			r.Get("/settings/extension-token", ext.GetToken)
			r.Post("/settings/extension-token", ext.RotateToken)
			r.Delete("/settings/extension-token", ext.RevokeToken)

			// Serve the packaged extension from this instance: there is no Web
			// Store listing, so self-hosters otherwise had no way to install it.
			extDL := handler.NewExtensionDownloadHandler(cfg.ExtensionDistDir)
			r.Get("/extension/download", extDL.Download)
			r.Get("/extension/download/status", extDL.Status)

			streams := handler.NewStreamsHandler(queries, eventPublisher)
			r.Get("/streams/status", streams.Status)
			r.Get("/streams/dead-letters", streams.DeadLetters)
			r.Get("/streams/replays", streams.Replays)
			r.Post("/streams/replays", streams.TriggerReplay)

			// Onboarding wizard
			onboarding := handler.NewOnboardingHandler(queries, llmRouter, logger)
			onboarding.SetCredits(credits)
			if mon != nil && cfg.ShouldRunMonitor() {
				onboarding.SetScanner(mon) // immediate first crawl; split deployments leave it to the worker tick
			}
			r.Get("/settings/onboarding", onboarding.GetOnboardingStatus)
			r.Patch("/settings/onboarding", onboarding.UpdateOnboarding)
			r.With(middleware.WorkspaceQuota(llmQuota)).Post("/settings/onboarding/analyze-url", onboarding.AnalyzeURL)
			r.Post("/settings/onboarding/complete", onboarding.Complete)

			// onboarding v2: brand profile, streamed analysis, listener builder, first value
			onboarding.SetKnowledge(kb)
			onboarding.SetPageReader(onboardingflow.TregPageReader(mon.Treg()))
			onboarding.SetCompetitorFinder(onboardingflow.NewCompetitorFinder(cfg.ExaAPIKey))
			r.Get("/brand-profile", onboarding.GetBrandProfile)
			r.Put("/brand-profile", onboarding.PutBrandProfile)
			r.With(middleware.WorkspaceQuota(llmQuota)).Post("/onboarding/analyze", onboarding.AnalyzeStream)
			r.With(middleware.WorkspaceQuota(llmQuota)).Post("/onboarding/listeners/build", onboarding.BuildListeners)
			r.Post("/onboarding/listeners/feedback", onboarding.SampleFeedback)
			r.Post("/onboarding/complete", onboarding.Complete)
			r.Get("/onboarding/first-value", onboarding.FirstValue)
			onboarding.SetSetupFacts(llmRouter != nil && mon.Treg().Enabled(), cfg.ResendAPIKey != "")
			r.Get("/onboarding/setup-status", onboarding.SetupStatus)
			// sources: mute lists, CSV export, keyword cadence + cost preview
			muteH := handler.NewMuteHandler(muteStore)
			r.Get("/mutes", muteH.List)
			r.Post("/mutes", muteH.Create)
			r.Delete("/mutes/{id}", muteH.Delete)
			exportH := handler.NewExportHandler(queries)
			r.Get("/mentions/export.csv", exportH.Mentions)
			r.Get("/leads/export.csv", exportH.Leads)
			cadenceH := handler.NewKeywordCadenceHandler(queries)
			r.Get("/keywords/cost-preview", cadenceH.CostPreview)
			r.Put("/keywords/{id}/cadence", cadenceH.Update)

			// UTM tracking links
			utm := handler.NewUTMHandler(queries, attrib)
			r.Get("/utm-links", utm.List)
			r.Post("/utm-links", utm.Create)
			r.Delete("/utm-links/{id}", utm.Delete)
			r.Post("/utm-links/{code}/conversion", utm.RecordConversion)

			// mcp: workspace API keys for MCP / public REST (not the BYOK /settings/api-keys)
			wsKeys := handler.NewWorkspaceAPIKeyHandler(queries)
			r.Get("/workspace-api-keys", wsKeys.List)
			r.Post("/workspace-api-keys", wsKeys.Create)
			r.Delete("/workspace-api-keys/{id}", wsKeys.Revoke)
			r.Get("/workspace-api-keys/tools", publicAPI.ToolCatalog)

			// chat: "Ask LeadEcho" in-app assistant (P2 #15)
			// tool gate: optional policy check, for the assistant and automations (off without TOOL_GATE_URL)
			gated := func(ts chat.ToolSet) chat.ToolSet {
				return chat.WithGate(ts, cfg.ToolGateURL, cfg.ToolGateToken, cfg.ToolGateMode, cfg.ToolGateWorkspaces, logger)
			}
			chatTools := gated(agentTools.WithResearch(toolDeps))
			chatH := handler.NewChatHandler(queries, chatTools, llmRouter, logger)
			chatH.SetLeadStore(queries)
			chatH.SetCredits(credits)
			// ops: operator console, email allowlist only (OPS_ADMIN_EMAILS)
			var opsTreg handler.TregBalance
			if t := mon.Treg(); t != nil {
				opsTreg = t
			}
			ops := handler.NewOpsHandler(queries, credits, opsTreg, handler.ParseOpsAdmins(cfg.OpsAdminEmails), logger)
			if rs != nil {
				ops.SetLeadEnricher(rs)
			}
			ops.SetLobby(lobby.New(cfg.LobbyURL, cfg.LobbySecretKey))
			ops.SetKeycloak(kcadmin.New(cfg.OIDCIssuer, cfg.KeycloakAdminURL, cfg.OIDCClientID, cfg.OIDCClientSecret))
			r.Get("/ops/me", ops.Me) // answers false for non-operators
			r.Route("/ops", func(r chi.Router) {
				r.Use(ops.RequireOps)
				r.Get("/overview", ops.Overview)
				r.Get("/workspaces", ops.Workspaces)
				r.Get("/audit", ops.Audit)
				r.Post("/paid-data-paused", ops.SetPaidDataPaused)
				r.Post("/improve-all", ops.ImproveAll)
				r.Post("/identity-backfill", ops.IdentityBackfill)
				r.Post("/workspaces/{id}/plan", ops.SetPlan)
				r.Post("/workspaces/{id}/credits", ops.AdjustCredits)
				r.Post("/workspaces/{id}/paid-data", ops.SetPaidData)
				r.Post("/workspaces/{id}/scanning", ops.SetScanning)
				r.Post("/workspaces/{id}/scan", ops.ScanNow)
				r.Get("/temp-accounts", ops.TempAccounts)
				r.Post("/temp-accounts", ops.CreateTempAccount)
				r.Post("/temp-accounts/{id}/claim", ops.CreateClaim)
				r.Delete("/temp-accounts/{id}", ops.DeleteTempAccount)
			})
			// feedback: Lobby's feedback widget for people Lobby lets report
			r.Get("/feedback/widget", handler.NewFeedbackHandler(lobby.New(cfg.LobbyURL, cfg.LobbySecretKey), logger).Widget)
			// billing: plan, balance, checkout and customer portal
			r.Get("/billing", billingH.Get)
			r.Post("/billing/checkout", billingH.Checkout)
			r.Post("/billing/portal", billingH.Portal)
			r.Put("/billing/prospecting", billingH.SetProspectDaily)
			r.With(middleware.WorkspaceQuota(llmQuota)).Post("/chat", chatH.Send)
			r.Get("/chat/threads", chatH.Threads)
			r.Get("/chat/threads/{id}/messages", chatH.Messages)
			r.Delete("/chat/threads/{id}", chatH.DeleteThread)
			r.Post("/chat/messages/{id}/confirm", chatH.Confirm)
			// overview: what happened, who to reply to, what to do
			overviewH := handler.NewOverviewHandler(queries, credits, logger)
			r.With(middleware.FeatureUse(queries, database.FeatureDemand, logger), middleware.FeatureUse(queries, database.FeatureCompetitors, logger)).Get("/overview", overviewH.Get)
			// market talk: news stories being retold, competitors promoting themselves
			r.With(middleware.FeatureUse(queries, database.FeatureCompetitors, logger)).Get("/market", handler.NewMarketHandler(queries, logger).Get)

			// demand: what the market is asking for
			if llmRouter != nil {
				demandH := handler.NewDemandHandler(&demand.Service{
					Store: demand.DBStore{Q: queries}, Model: llmRouter, Credits: credits, Logger: logger,
				}, logger)
				r.With(middleware.FeatureUse(queries, database.FeatureDemand, logger)).Get("/demand", demandH.Get)
				r.With(middleware.WorkspaceQuota(llmQuota)).Post("/demand/refresh", demandH.Refresh)
				r.With(middleware.WorkspaceQuota(llmQuota)).Post("/demand/themes/{id}/ship", demandH.Ship)
			}
			// competitor watch: the competitors LeadEcho found, their sources and moves
			if llmRouter != nil {
				compH := handler.NewCompetitorsHandler(competitors.NewService(db, queries, llmRouter, mon, credits, cfg.ExaAPIKey, logger), logger)
				r.With(middleware.FeatureUse(queries, database.FeatureCompetitors, logger)).Get("/competitors", compH.List)
				r.With(middleware.WorkspaceQuota(llmQuota)).Post("/competitors", compH.Create)
				r.With(middleware.WorkspaceQuota(llmQuota)).Post("/competitors/setup", compH.Setup)
				r.Patch("/competitors/{id}", compH.Update)
				r.Delete("/competitors/{id}", compH.Delete)
				r.Get("/competitors/{id}/people", compH.People)
				r.Post("/competitors/{id}/sources", compH.AddSource)
				r.Delete("/competitors/{id}/sources/{sourceID}", compH.DeleteSource)
			}
			r.Get("/chat/customers", chatH.GetCustomers)
			r.Put("/chat/customers", chatH.PutCustomers)
			// end chat
			// automations (P2 #17): scheduled playbooks + prompt library
			autoH := handler.NewAutomationHandler(queries, automation.NewService(queries, gated(agentTools),
				cfg.ResendAPIKey, cfg.DigestFromEmail, cfg.FrontendURL, logger))
			r.Get("/automations", autoH.List)
			r.Post("/automations", autoH.Create)
			r.Get("/automations/{id}", autoH.Get)
			r.Put("/automations/{id}", autoH.Update)
			r.Delete("/automations/{id}", autoH.Delete)
			r.With(middleware.WorkspaceQuota(llmQuota)).Post("/automations/{id}/run", autoH.Run)
			r.Get("/automations/{id}/runs", autoH.Runs)
			r.Get("/skills", handler.ListSkills)
			// end automations

			// workflows: real-time rules run after each lead is scored
			wfH := handler.NewWorkflowHandler(queries)
			r.Get("/workflows", wfH.List)
			r.Post("/workflows", wfH.Create)
			r.Post("/workflows/preview", wfH.Preview)
			r.Put("/workflows/{id}", wfH.Update)
			r.Delete("/workflows/{id}", wfH.Delete)
			r.Get("/workflows/{id}/runs", wfH.Runs)
		})

		// Extension signal ingestion — separate auth (X-Extension-Key). CORS for the
		// chrome-extension:// origin is handled by the global CORS middleware.
		r.Group(func(r chi.Router) {
			r.Use(middleware.ExtensionKeyAuth(queries))
			r.Post("/extension/signals", ext.IngestSignals)
			r.Get("/extension/mentions", ext.ListMentions)
			r.Get("/extension/reply-queue", ext.GetReplyQueue)
			r.Patch("/extension/replies/{id}/mark-posted", ext.MarkReplyPosted)
		})
	})

	return r
}
