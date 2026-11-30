package platform

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"leadecho/internal/api/handler"
	"leadecho/internal/auth"
	"leadecho/internal/billing"
	"leadecho/internal/browser"
	"leadecho/internal/config"
	"leadecho/internal/crmsync"
	"leadecho/internal/crypto"
	"leadecho/internal/database"
	"leadecho/internal/enrich" // enrich feature
	"leadecho/internal/events/publishers"
	streamredis "leadecho/internal/events/redis"
	"leadecho/internal/identity"
	"leadecho/internal/knowledge"
	"leadecho/internal/llm"
	"leadecho/internal/metrics"
	"leadecho/internal/monitor"
	"leadecho/internal/onboarding"
	"leadecho/internal/reply"
	"leadecho/internal/researcher"
	"leadecho/internal/sandbox"
	"leadecho/internal/streamworkers"
	"leadecho/internal/subrules"
	"leadecho/internal/treg" // treg feature
	"leadecho/internal/workflow"
)

type Shared struct {
	Config         *config.Config
	Logger         zerolog.Logger
	DB             *pgxpool.Pool
	Redis          *goredis.Client
	Queries        *database.Queries
	LLMRouter      *llm.Router
	StreamClient   *streamredis.Client
	EventPublisher *publishers.Publisher
	Scrapling      *browser.ScraplingClient
	Knowledge      *knowledge.Service
	Researcher     *researcher.Service
	Monitor        *monitor.Monitor
	ReplyDrafter   *reply.Drafter
	WorkflowEngine *workflow.Engine
}

func Bootstrap(ctx context.Context, logger zerolog.Logger) (*Shared, error) {
	cfg, err := config.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	db, err := database.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	redis, err := database.NewRedisClient(ctx, cfg.RedisURL)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("connect redis: %w", err)
	}

	queries := database.New(db)
	encKey := crypto.DeriveKey(cfg.EncryptionKeyOrDefault())

	llmRouter := llm.NewRouter(queries, encKey, llm.SystemKeys{
		NVIDIAAPIKey:     cfg.NVIDIAAPIKey,
		NVIDIAModel:      cfg.NVIDIAModel,
		DeepSeekAPIKey:   cfg.DeepSeekAPIKey,
		GLMAPIKey:        cfg.GLMAPIKey,
		OpenAIAPIKey:     cfg.OpenAIAPIKey,
		OllamaAPIKey:     cfg.OllamaAPIKey,
		AnthropicAPIKey:  cfg.AnthropicAPIKey,
		OllamaModel:      cfg.OllamaModel,
		VoyageAPIKey:     cfg.VoyageAPIKey,
		OpenRouterAPIKey: cfg.OpenRouterAPIKey,
		OpenRouterModel:  cfg.OpenRouterModel,
	}, logger)

	streamClient := streamredis.NewClient(redis, logger)
	eventPublisher := publishers.New(queries, streamClient, logger)

	var scrapling *browser.ScraplingClient
	if cfg.ScraplingURL != "" {
		scrapling = browser.NewScrapling(cfg.ScraplingURL, cfg.ScraplingToken)
	}

	knowledgeSvc := knowledge.NewService(queries, llmRouter, logger)
	researcherSvc := researcher.NewService(queries, logger)

	mon := monitor.New(
		queries,
		logger,
		cfg.ResendAPIKey,
		llmRouter,
		scrapling,
		cfg.ExaAPIKey,
		eventPublisher,
		cfg.StreamsEnabled,
		cfg.StreamsDualWriteEnabled,
		cfg.StreamsInlineFallbackEnabled,
		cfg.StreamsEnabled && cfg.StreamsQualifierConsumerEnabled,
		researcherSvc,
	)
	mon.SetGoogleNewsEnabled(cfg.GoogleNewsEnabled)
	// treg feature: hosted X/LinkedIn sources + Reddit comment search.
	tregClient := treg.New(treg.Config{Token: cfg.TregToken, OrgID: cfg.TregOrgID, BaseURL: cfg.TregBaseURL, MaxCostMicro: cfg.TregMaxCostMicro}, queries, logger)
	mon.SetTreg(tregClient)
	// billing: prepaid credits meter treg calls, scoring and drafts.
	credits := billing.New(queries, cfg.CreditsEnforced())
	// Every treg call: global /ops switch, the workspace's paid-data access,
	// then one credit. Identical calls within TREG_CACHE_TTL are free.
	tregClient.SetMeter(billing.NewPaidDataMeter(queries, credits))
	if c := treg.NewRedisCache(redis); c != nil {
		tregClient.SetCache(c, cfg.TregCacheTTL)
		mon.SetTregState(c)
	}
	mon.SetCredits(credits)
	mon.SetRedditCommentsEnabled(cfg.RedditCommentsEnabled)
	mon.SetBlueskyCredentials(cfg.BlueskyHandle, cfg.BlueskyAppPassword) // sources
	crm := crmsync.NewDispatcher(queries, encKey, logger)
	mon.SetCRMSync(crm)
	// enrich: treg enrichment of qualified leads + tracked profile polling.
	enricher := enrich.New(tregClient, queries, cfg.EnrichDailyCap, cfg.TregCustomerDailyCapMicro, logger)
	researcherSvc.SetEnricher(enricher)
	researcherSvc.SetCRM(crm)
	// identity: tier a (public profiles, cached for every workspace) and tier b
	// (research agent in an E2B sandbox) find the key the paid lookup needs.
	var identityCache identity.Cache
	if c := treg.NewRedisCache(redis); c != nil {
		identityCache = c
	}
	researcherSvc.SetIdentity(identity.New(cfg.GitHubToken, identityCache))
	sandboxes := sandbox.New(cfg.E2BAPIKey, cfg.E2BTemplate)
	researcherSvc.SetPersonAgent(llmRouter, func() researcher.SandboxSession {
		if s := sandboxes.Open(); s != nil {
			return s
		}
		return nil // no E2B key: web search and fetch only
	}, cfg.IdentityAgentDailyCap, cfg.IdentityAgentGlobalCap)
	researcherSvc.SetDossierWriter(llmRouter, cfg.PersonDossierDailyCap) // Person360 profiles
	mon.SetTrackedProfilesInterval(time.Duration(cfg.TrackedProfilesPollHours) * time.Hour)
	mon.AddExampleSource(onboarding.CalibrationSource{Store: queries}) // onboarding samples -> scorer few-shot

	replyDrafter := reply.NewDrafter(queries, llmRouter, scrapling, knowledgeSvc)
	replyDrafter.SetCredits(credits)
	replyDrafter.SetShortLinkBase(cfg.FrontendURL) // voice: tracked links at draft time
	// ban-safe: subreddit rules the way posts are read (Reddit API, else treg),
	// cached in Redis for a week per subreddit. The treg call is platform
	// overhead ($0.00025 per subreddit per week, shared by every workspace):
	// its own client, ledgered like any call, gated only by the /ops pause,
	// never by a workspace's paid-data flag or credits.
	overheadTreg := treg.New(treg.Config{Token: cfg.TregToken, OrgID: cfg.TregOrgID, BaseURL: cfg.TregBaseURL, MaxCostMicro: cfg.TregMaxCostMicro}, queries, logger)
	if overheadTreg.Enabled() {
		overheadTreg.SetMeter(billing.OverheadMeter{Credits: credits})
	}
	mon.SetSearchRankTreg(overheadTreg) // threads that rank on Google: ~$0.008 per workspace per week
	replyDrafter.SetSubredditRules(subrules.New(monitor.SubredditRulesFetcher(monitor.DefaultPublicSources(), overheadTreg), treg.NewRedisCache(redis)))
	workflowEngine := workflow.NewEngine(queries, logger)
	workflowEngine.SetDrafter(func(ctx context.Context, wsID, mentionID string) error {
		_, err := replyDrafter.DraftForMention(ctx, wsID, mentionID)
		return err
	})
	workflowEngine.SetCRM(crm)
	workflowEngine.SetMail(cfg.ResendAPIKey, cfg.DigestFromEmail)
	workflowEngine.SetAppURL(cfg.FrontendURL)
	mon.SetWorkflows(workflowEngine) // real-time workflows run inline after scoring
	mon.SetAutoDrafter(replyDrafter) // strong post leads arrive with a draft (free, capped per day)
	// "your first leads are ready": one email per workspace
	mon.SetMail(auth.Resend{APIKey: cfg.ResendAPIKey, From: cfg.DigestFromEmail}, cfg.FrontendURL)
	if llmRouter != nil {
		mon.SetHiringPlanner(llmRouter)
		mon.SetProspectJudge(llmRouter)
		mon.SetKeywordReviewer(llmRouter)
		mon.SetLeadVerdicter(llmRouter) // strong leads arrive with a "worth replying?" verdict
	}
	if enricher.Enabled() {
		mon.SetContactVerifier(enricher)
	}

	return &Shared{
		Config:         cfg,
		Logger:         logger,
		DB:             db,
		Redis:          redis,
		Queries:        queries,
		LLMRouter:      llmRouter,
		StreamClient:   streamClient,
		EventPublisher: eventPublisher,
		Scrapling:      scrapling,
		Knowledge:      knowledgeSvc,
		Researcher:     researcherSvc,
		Monitor:        mon,
		ReplyDrafter:   replyDrafter,
		WorkflowEngine: workflowEngine,
	}, nil
}

func (s *Shared) Close() {
	if s.Redis != nil {
		s.Redis.Close()
	}
	if s.DB != nil {
		s.DB.Close()
	}
}

func (s *Shared) StartMonitor(ctx context.Context, interval time.Duration) {
	if !s.Config.ShouldRunMonitor() {
		s.Logger.Info().Msg("monitor disabled")
		return
	}
	go s.Monitor.Run(ctx, interval)
}

func (s *Shared) StartStreamWorkers(ctx context.Context) {
	if !s.Config.ShouldRunStreamWorkers() {
		s.Logger.Info().Msg("stream workers disabled for this process role")
		return
	}
	streamworkers.New(streamworkers.Options{
		Config:         s.Config,
		Logger:         s.Logger,
		Queries:        s.Queries,
		StreamClient:   s.StreamClient,
		Monitor:        s.Monitor,
		ReplyDrafter:   s.ReplyDrafter,
		WorkflowEngine: s.WorkflowEngine,
	}).Start(ctx)
}

func (s *Shared) StartMetricsCollector(ctx context.Context) {
	if !s.Config.MetricsEnabled || !s.Config.StreamsEnabled {
		return
	}
	collector := metrics.NewCollector(s.StreamClient, s.Queries, s.Logger, s.Config.MetricsCollectInterval())
	go collector.Run(ctx)
}

func (s *Shared) ServeAuxHTTP(ctx context.Context, addr string) *http.Server {
	mux := http.NewServeMux()
	health := handler.NewHealthHandler(s.DB, s.Redis)
	mux.HandleFunc("/healthz", health.Healthz)
	mux.HandleFunc("/readyz", health.Readyz)
	if s.Config.MetricsEnabled {
		mux.Handle("/metrics", metrics.Handler())
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  30 * time.Second,
	}

	go func() {
		s.Logger.Info().Str("addr", addr).Msg("auxiliary HTTP server started")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.Logger.Error().Err(err).Msg("auxiliary HTTP server error")
		}
	}()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	return srv
}

func NewLogger() zerolog.Logger {
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()
	if os.Getenv("ENVIRONMENT") == "development" {
		logger = logger.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	}
	return logger
}

func WaitForSignal(cancel context.CancelFunc) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	cancel()
}
