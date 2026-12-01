package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"leadecho/internal/ai"
	"leadecho/internal/billing"
	"leadecho/internal/crmsync"
	"leadecho/internal/database"
	"leadecho/internal/events"
	"leadecho/internal/events/publishers"
	"leadecho/internal/llm"
	"leadecho/internal/workflow"
)

// batchScoreMentions runs the 4-stage auto-scoring pipeline on newly inserted mentions.
// Called after each workspace's crawl batch, before notifications.
func (m *Monitor) batchScoreMentions(ctx context.Context, wsID string, alerts []mentionAlert) {
	if len(alerts) == 0 {
		return
	}

	// The customer's own posts are not leads: don't pay to score them.
	product, about := "", ""
	var own brand
	if bp, err := m.q.GetBrandProfile(ctx, wsID); err == nil {
		product, about, own = bp.Product, filterAbout(bp), newBrand(bp.Product, bp.SourceUrl)
	}

	// Collect scoreable mentions (pass Stage 0 rules filter)
	var scoreable []mentionAlert
	for _, a := range alerts {
		switch {
		case ownAccount(a.Author, product):
			m.markStageFiltered(ctx, a, "stage0_own_post", "posted by your own account")
		case brandNotNamed(a, own): // posts stored before the insert path checked this
			m.markStageFiltered(ctx, a, "stage0_brand_not_named", "found by a keyword with your product's name, but the post does not mention it")
		case scoreStage1Rules(a.Title, a.Content):
			scoreable = append(scoreable, a)
		default:
			m.markStageFiltered(ctx, a, "stage0_rules", "failed rules pre-filter")
		}
	}
	if len(scoreable) == 0 {
		return
	}

	// billing: one credit per post sent to the AI. Posts beyond the balance
	// stay unscored (no stage) and the backfill scores them once credits return.
	// An operator's re-score is not the customer's spend: no credits taken.
	if m.llmRouter != nil && m.credits.Enforced() && !operatorRescore(ctx) {
		taken, err := m.credits.Take(ctx, wsID, len(scoreable), billing.ReasonPost)
		if err != nil {
			m.logger.Error().Err(err).Str("workspace_id", wsID).Msg("scorer: credit check failed, not scoring")
			return
		}
		if taken < len(scoreable) {
			m.logger.Info().Int("left_unscored", len(scoreable)-taken).Str("workspace_id", wsID).Msg("scorer: out of credits")
			scoreable = scoreable[:taken]
		}
		if len(scoreable) == 0 {
			return
		}
	}

	// Stage 1: LLM spam/noise filter (cheap model via TaskFilter)
	if m.llmRouter != nil {
		bulk := bulkFilterPairs(m.keywordYield(ctx, wsID))
		stories := m.marketStories(ctx, wsID, about)
		keep := make([]bool, len(scoreable))
		m.forEachConcurrent(ctx, len(scoreable), func(i int) {
			a := scoreable[i]
			fctx := ctx
			if bulk[[2]string{a.Keyword, a.Platform}] { // many posts, no lead: the cheapest filter
				fctx = llm.WithBulkFilter(ctx)
			}
			fr, err := m.llmRouter.FilterMention(fctx, wsID, a.Title, a.Content, a.Platform, about, stories)
			if err != nil {
				m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("scorer: stage1 filter failed, fail-open")
				keep[i] = true
				return
			}
			m.recordMarket(ctx, a, fr)
			if !fr.Pass {
				m.markStageFiltered(ctx, a, "stage1_spam_filter", fr.Reason)
				return
			}
			keep[i] = true
		})
		var passed []mentionAlert
		for i, a := range scoreable {
			if keep[i] {
				passed = append(passed, a)
			}
		}
		scoreable = passed
	}
	if len(scoreable) == 0 {
		return
	}

	// Stage 2: Batch embed + semantic matching (if embedder configured)
	type scored struct {
		alert      mentionAlert
		similarity float64
	}
	var candidates []scored

	if m.llmRouter != nil {
		m.ensurePainPointEmbeddings(ctx, wsID)
		// Batch embed all scoreable content
		texts := make([]string, len(scoreable))
		for i, a := range scoreable {
			text := a.Content
			if a.Title != "" {
				text = a.Title + "\n\n" + text
			}
			// Truncate to ~2000 chars to avoid huge embedding costs.
			// Slice on a rune boundary: a plain text[:2000] byte slice can cut a
			// multi-byte character in half and hand invalid UTF-8 to the embedding
			// provider, which matters for the non-English communities we crawl.
			text = truncateRunes(text, 2000)
			texts[i] = text
		}

		vectors, err := m.llmRouter.EmbedTexts(ctx, wsID, llm.TaskEmbedMentions, texts)
		if err != nil {
			m.logger.Error().Err(err).Msg("scorer: failed to batch embed mentions")
			// Fall through without embeddings — still try to classify
			for _, a := range scoreable {
				candidates = append(candidates, scored{alert: a, similarity: 0})
			}
		} else {
			// Store embeddings and find similar pain points
			for i, a := range scoreable {
				// The embedder returned fewer vectors than inputs (shouldn't
				// happen, but be defensive): don't silently drop the remaining
				// mentions — pass them to classification with no similarity,
				// matching the embed-failure fallback path above.
				if i >= len(vectors) {
					candidates = append(candidates, scored{alert: a, similarity: 0})
					continue
				}

				// Store the embedding
				if err := m.q.UpdateMentionEmbedding(ctx, database.UpdateMentionEmbeddingParams{
					ContentEmbedding: &vectors[i],
					ID:               a.ID,
				}); err != nil {
					m.logger.Error().Err(err).Str("mention_id", a.ID).Msg("scorer: failed to store embedding")
				}

				// Find similar pain points
				bestSim := 0.0
				similar, err := m.q.FindSimilarPainPoints(ctx, database.FindSimilarPainPointsParams{
					QueryEmbedding: &vectors[i],
					WorkspaceID:    wsID,
					Lim:            3,
				})
				if err != nil {
					m.logger.Error().Err(err).Msg("scorer: failed to find similar pain points")
				} else if len(similar) > 0 {
					bestSim = similar[0].Similarity
				}

				// A re-score never lets this cheap gate overrule the model's
				// earlier lead verdict: it dropped real leads (similarity
				// 0.30-0.40) and left their lead rows with no score.
				if lowPainPointSimilarity(len(similar), bestSim) && !m.rescoringLead(ctx, wsID, a.ID) {
					// Low similarity, update metadata and skip
					if _, err := m.q.UpdateMentionScoring(ctx, database.UpdateMentionScoringParams{
						ID:              a.ID,
						WorkspaceID:     wsID,
						ScoringMetadata: jsonBytes(map[string]any{"stage": "stage2_low_similarity", "best_similarity": bestSim, "auto_scored": true, "rubric": ScoringRubric}),
						AwarenessLevel:  pgtype.Text{},
					}); err != nil {
						m.logger.Error().Err(err).Str("mention_id", a.ID).Msg("scorer: failed to record stage2 filter")
					} else {
						tallyOf(ctx).verdict()
						m.demoted(ctx, a)
					}
					continue
				}

				candidates = append(candidates, scored{alert: a, similarity: bestSim})
			}
		}
	} else {
		// No embedder — pass all to classification
		for _, a := range scoreable {
			candidates = append(candidates, scored{alert: a, similarity: 0})
		}
	}

	if len(candidates) == 0 || m.llmRouter == nil {
		return
	}

	// Stage 3: Intent classification (bounded parallel LLM calls)
	leadMin := m.leadLine(ctx, wsID) // once per batch: every alert here is wsID's
	m.forEachConcurrent(ctx, len(candidates), func(i int) {
		m.classifyAndStore(ctx, wsID, candidates[i].alert, candidates[i].similarity, leadMin)
	})
	if !verdictsOnly(ctx) {
		m.notifyFirstLeads(ctx, wsID)
	}

	m.logger.Info().
		Int("total", len(alerts)).
		Int("scored", len(candidates)).
		Str("workspace_id", wsID).
		Msg("scorer: batch scoring complete")
}

// backfillUnclassified picks up mentions with intent IS NULL that were inserted
// in earlier ticks but never scored (usually because no AI provider was configured
// at the time). It converts them to mentionAlerts and runs them through the same
// batch scoring pipeline.
func (m *Monitor) backfillUnclassified(ctx context.Context, wsID string) {
	unclassified, err := m.q.ListUnclassifiedMentions(ctx, database.ListUnclassifiedMentionsParams{
		WorkspaceID: wsID,
		Lim:         50,
	})
	if err != nil {
		m.logger.Error().Err(err).Str("workspace_id", wsID).Msg("backfill: failed to list unclassified mentions")
		return
	}
	if len(unclassified) == 0 {
		return
	}

	m.logger.Info().
		Int("count", len(unclassified)).
		Str("workspace_id", wsID).
		Msg("backfill: scoring previously unclassified mentions")

	alerts := make([]mentionAlert, 0, len(unclassified))
	for _, u := range unclassified {
		alerts = append(alerts, mentionAlert{
			ID:          u.ID,
			WorkspaceID: u.WorkspaceID,
			Platform:    string(u.Platform),
			Title:       u.Title.String,
			URL:         u.Url,
			Content:     u.Content,
			Author:      u.AuthorUsername.String,
		})
	}
	m.batchScoreMentions(ctx, wsID, alerts)
}

func (m *Monitor) publishMentionScored(ctx context.Context, alert mentionAlert, result *ai.ClassifyResult) {
	if !m.streamsEnabled || m.eventPublisher == nil {
		return
	}

	env, err := events.NewEnvelope(
		events.EventTypeMentionScored,
		events.AggregateTypeMention,
		alert.ID,
		"scorer",
		alert.WorkspaceID,
		fmt.Sprintf("%s:%s", events.EventTypeMentionScored, alert.ID),
		events.MentionScoredPayload{
			MentionID:             alert.ID,
			WorkspaceID:           alert.WorkspaceID,
			Platform:              alert.Platform,
			Title:                 alert.Title,
			URL:                   alert.URL,
			Author:                alert.Author,
			Content:               alert.Content,
			Intent:                result.Intent,
			AwarenessLevel:        result.AwarenessLevel,
			RelevanceScore:        float32(result.RelevanceScore),
			ConversionProbability: float32(result.ConversionProbability),
			ScoringStage:          "stage3_classified",
		},
	)
	if err != nil {
		m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: build mention.scored")
		return
	}
	if _, err := m.eventPublisher.Publish(ctx, env); err != nil {
		// A duplicate idempotency key just means this event was already
		// emitted (e.g. the mention is being re-scored). Not an error.
		if errors.Is(err, publishers.ErrDuplicateEvent) {
			m.logger.Debug().Str("mention_id", alert.ID).Msg("streams: mention.scored already published")
		} else {
			m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: publish mention.scored")
		}
	}

	notifyEnv, err := events.NewEnvelope(
		events.EventTypeMentionNotificationRequest,
		events.AggregateTypeMention,
		alert.ID,
		"scorer",
		alert.WorkspaceID,
		fmt.Sprintf("%s:%s", events.EventTypeMentionNotificationRequest, alert.ID),
		events.MentionNotificationRequestedPayload{
			MentionID:   alert.ID,
			WorkspaceID: alert.WorkspaceID,
			Platform:    alert.Platform,
			Keyword:     alert.Keyword,
			Title:       alert.Title,
			URL:         alert.URL,
			Author:      alert.Author,
			Score:       float32(result.RelevanceScore),
		},
	)
	if err != nil {
		m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: build notification request")
		return
	}
	if _, err := m.eventPublisher.Publish(ctx, notifyEnv); err != nil {
		if errors.Is(err, publishers.ErrDuplicateEvent) {
			m.logger.Debug().Str("mention_id", alert.ID).Msg("streams: notification request already published")
		} else {
			m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: publish notification request")
		}
	}

	m.publishWorkflowTrigger(ctx, alert, result)
}

func (m *Monitor) publishWorkflowTrigger(ctx context.Context, alert mentionAlert, result *ai.ClassifyResult) {
	if !m.streamsEnabled || m.eventPublisher == nil {
		return
	}

	env, err := events.NewEnvelope(
		events.EventTypeWorkflowTriggerRequested,
		events.AggregateTypeWorkflow,
		alert.ID,
		"scorer",
		alert.WorkspaceID,
		fmt.Sprintf("%s:%s", events.EventTypeWorkflowTriggerRequested, alert.ID),
		events.WorkflowTriggerRequestedPayload{
			MentionID:             alert.ID,
			WorkspaceID:           alert.WorkspaceID,
			Platform:              alert.Platform,
			Title:                 alert.Title,
			URL:                   alert.URL,
			Author:                alert.Author,
			Content:               alert.Content,
			Intent:                result.Intent,
			AwarenessLevel:        result.AwarenessLevel,
			RelevanceScore:        float32(result.RelevanceScore),
			ConversionProbability: float32(result.ConversionProbability),
		},
	)
	if err != nil {
		m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: build workflow trigger")
		return
	}
	if _, err := m.eventPublisher.Publish(ctx, env); err != nil {
		// A duplicate idempotency key just means this event was already
		// emitted (e.g. the mention is being re-scored). Not an error.
		if errors.Is(err, publishers.ErrDuplicateEvent) {
			m.logger.Debug().Str("mention_id", alert.ID).Msg("streams: workflow trigger already published")
		} else {
			m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: publish workflow trigger")
		}
	}
}

// SignalAlert is the public-facing type for extension-sourced mentions entering the pipeline.
type SignalAlert struct {
	ID       string
	Platform string
	Title    string
	URL      string
	Author   string
	Content  string
}

// IngestSignals runs the extension mention pipeline on pre-inserted mentions.
// When streams are enabled it dual-writes/publishes mention.ingested events.
func (m *Monitor) IngestSignals(ctx context.Context, wsID string, alerts []SignalAlert) {
	m.ProcessIngestedSignals(ctx, wsID, alerts)
}

// minPainPointSimilarity is the cosine similarity a post needs to the nearest
// embedded pain point to reach classification. Pain points are short labels
// ("No budget for acquisition"), so a full post rarely measures high: at 0.40
// the cut dropped real first-customer asks (0.31-0.398) while the noise filter
// before it dropped none. 0.30 costs about 13% more classifications.
const minPainPointSimilarity = 0.30

// lowPainPointSimilarity: skip only when the workspace has embedded pain
// points to compare against and the nearest is too far. No embedded pain
// points (or a failed lookup) means classify everything, never drop it all.
func lowPainPointSimilarity(matches int, best float64) bool {
	return matches > 0 && best < minPainPointSimilarity
}

// filterAbout tells the noise filter what the product is and who buys it.
func filterAbout(bp database.BrandProfile) string {
	if bp.Product == "" || bp.Overview == "" {
		return ""
	}
	// Clip the overview, not the whole line: who buys it is the part the
	// filter needs most.
	about := bp.Product + ": " + truncateRunes(bp.Overview, 450)
	if who := strings.TrimSpace(bp.TargetAudience); who != "" {
		about += " Bought by: " + who
	}
	// The problems it solves: what a relevant post talks about. They also
	// lift the filter's cached prefix (instructions + this) past the 512-token
	// minimum, below which nothing was cached.
	var pains []ai.PainPointDetail
	_ = json.Unmarshal(bp.PainPoints, &pains) // a bad blob just means none
	var ps []string
	for _, pp := range pains {
		if t := strings.TrimSpace(pp.Problem); t != "" && len(ps) < 8 {
			ps = append(ps, truncateRunes(t, 160))
		}
	}
	if len(ps) > 0 {
		about += "\nProblems it solves: " + strings.Join(ps, "; ")
	}
	return about
}

// minRulesText is the shortest title+body that reaches the AI. Short is not
// noise: "Anyone switched from Plaud to Wispr Flow?" is a Reddit title with an
// empty body, and among the best posts a listener can find.
const minRulesText = 20

// scoreStage1Rules is a zero-cost rules pre-filter (Stage 0). Returns true if
// the mention should proceed. The title counts: on Reddit the question is
// often the whole title.
func scoreStage1Rules(title, content string) bool {
	text := strings.TrimSpace(strings.TrimSpace(title) + " " + strings.TrimSpace(content))
	if utf8.RuneCountInString(text) < minRulesText {
		return false
	}
	// A bare link (an X Article arrives as just its URL) has nothing to judge:
	// don't pay the AI filter to drop it.
	if !strings.ContainsAny(text, " \t\n") && strings.HasPrefix(text, "http") {
		return false
	}

	lower := strings.ToLower(text)

	// Skip obvious spam patterns
	spamPatterns := []string{
		"click here to win",
		"free money",
		"limited time offer",
		"act now",
		"buy followers",
		"crypto airdrop",
	}
	for _, p := range spamPatterns {
		if strings.Contains(lower, p) {
			return false
		}
	}

	return true
}

// rescoringLead: an operator re-score of a post that is already a lead.
func (m *Monitor) rescoringLead(ctx context.Context, ws, mentionID string) bool {
	if !operatorRescore(ctx) {
		return false
	}
	_, err := m.q.GetLeadByMention(ctx, database.GetLeadByMentionParams{MentionID: pgUUID(mentionID), WorkspaceID: ws})
	return err == nil
}

// operatorRescore: an operator's re-score of posts already scored, which the
// customer is not charged for.
func operatorRescore(ctx context.Context) bool {
	k := forcedScan(ctx)
	return k == ScanRescore || k == ScanRescoreLeads
}

// verdictsOnly: the leads re-score changes verdicts and nothing else: no
// leads row (no paid enrichment, no CRM event), no workflow, no draft, no
// event for the streams pipeline, no first-leads email.
func verdictsOnly(ctx context.Context) bool { return forcedScan(ctx) == ScanRescoreLeads }

// markStageFiltered records a post dropped before classification. Its intent
// and score are cleared, so a post that was a lead stops being one.
func (m *Monitor) markStageFiltered(ctx context.Context, alert mentionAlert, stage, reason string) {
	if operatorRescore(ctx) {
		// A post that was classified before keeps its tags otherwise.
		_ = m.q.UpdateMentionTags(ctx, database.UpdateMentionTagsParams{IntentTags: []string{}, ID: alert.ID, WorkspaceID: alert.WorkspaceID})
	}
	if _, err := m.q.UpdateMentionScoring(ctx, database.UpdateMentionScoringParams{
		ID:          alert.ID,
		WorkspaceID: alert.WorkspaceID,
		ScoringMetadata: jsonBytes(map[string]any{
			"stage":       stage,
			"auto_scored": true,
			"reason":      reason,
			"filtered":    true,
			"rubric":      ScoringRubric,
		}),
		AwarenessLevel: pgtype.Text{},
	}); err != nil {
		m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("scorer: failed to record a filtered post")
		return
	}
	tallyOf(ctx).verdict()
	m.demoted(ctx, alert)
}

// demoted: an operator's re-score found the post is no longer a lead, so it
// leaves "needs review" too (the re-screen record stays). A new post has no
// review flag to clear.
func (m *Monitor) demoted(ctx context.Context, alert mentionAlert) {
	if !operatorRescore(ctx) {
		return
	}
	if err := m.q.ClearMentionEscalation(ctx, alert.WorkspaceID, alert.ID); err != nil {
		m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("scorer: failed to clear a demoted post's review flag")
	}
}

// qualifyAsLead auto-creates a lead for high-intent mentions.
func (m *Monitor) qualifyAsLead(ctx context.Context, alert mentionAlert, result *ai.ClassifyResult) {
	lead, err := m.q.CreateLead(ctx, database.CreateLeadParams{
		WorkspaceID: alert.WorkspaceID,
		MentionID:   pgUUID(alert.ID),
		Stage:       database.LeadStageProspect,
		Username:    pgtype.Text{String: alert.Author, Valid: alert.Author != ""},
		Platform:    database.NullPlatformType{PlatformType: database.PlatformType(alert.Platform), Valid: true},
		ProfileUrl:  pgtype.Text{},
		Tags:        []string{"auto-qualified"},
		Metadata:    jsonBytes(map[string]any{"auto_scored": true, "relevance": result.RelevanceScore, "intent": result.Intent}),
	})
	if err != nil {
		if !isDuplicateError(err) {
			m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("scorer: failed to create lead")
		}
		return
	}
	m.logger.Info().Str("mention_id", alert.ID).Float64("relevance", result.RelevanceScore).Str("intent", result.Intent).Msg("scorer: auto-qualified lead")

	if m.enricher != nil {
		m.enricher.EnrichLeadAsync(lead.ID, alert.WorkspaceID)
	}
	m.crm.Emit(alert.WorkspaceID, crmsync.Event{Type: crmsync.EventLeadCreated, LeadID: lead.ID})

	if !m.streamsEnabled || m.eventPublisher == nil {
		return
	}
	env, err := events.NewEnvelope(
		events.EventTypeMentionQualified,
		events.AggregateTypeMention,
		alert.ID,
		"lead_qualifier",
		alert.WorkspaceID,
		fmt.Sprintf("%s:%s", events.EventTypeMentionQualified, alert.ID),
		events.MentionQualifiedPayload{
			MentionID:   alert.ID,
			WorkspaceID: alert.WorkspaceID,
			Intent:      result.Intent,
			Score:       float32(result.RelevanceScore),
		},
	)
	if err != nil {
		m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: build mention.qualified")
		return
	}
	if _, err := m.eventPublisher.Publish(ctx, env); err != nil {
		// A duplicate idempotency key just means this event was already
		// emitted (e.g. the mention is being re-scored). Not an error.
		if errors.Is(err, publishers.ErrDuplicateEvent) {
			m.logger.Debug().Str("mention_id", alert.ID).Msg("streams: mention.qualified already published")
		} else {
			m.logger.Error().Err(err).Str("mention_id", alert.ID).Msg("streams: publish mention.qualified")
		}
	}
}

// classifyAndStore runs stage 3 (intent) and stage 4 (lead qualification) for
// one mention; leadMin is the workspace's line for posts (Monitor.leadLine).
func (m *Monitor) classifyAndStore(ctx context.Context, wsID string, a mentionAlert, similarity, leadMin float64) {
	c := struct {
		alert      mentionAlert
		similarity float64
	}{a, similarity}
	sc := m.scoringContextFor(ctx, wsID, c.alert.ID)
	result, err := m.llmRouter.ClassifyIntent(ctx, wsID, c.alert.Title, c.alert.Content, c.alert.Platform, sc)
	if err != nil {
		// Record the failure. Without this the mention keeps null scoring
		// metadata, which is indistinguishable from "never reached stage 3":
		// it is not retried, not surfaced as filtered, and silently stalls.
		m.logger.Error().Err(err).Str("mention_id", c.alert.ID).Msg("scorer: classification failed")
		if verdictsOnly(ctx) {
			// Keep the old verdict but mark the post tried: one refused post
			// must not hold up the run (a re-score once stopped at 0 posts).
			stage := classifyErrorStage(err)
			if err := m.q.StampMentionScoredAt(ctx, wsID, c.alert.ID, stage); err != nil {
				m.logger.Error().Err(err).Str("mention_id", c.alert.ID).Msg("scorer: failed to stamp a failed re-score")
				return
			}
			tallyOf(ctx).failure(stage == "stage3_refused")
			return
		}
		if forcedScan(ctx) == ScanRescore {
			// The post already has a verdict: a failed second opinion must not
			// erase it. Left unstamped, the next re-score tries it again.
			return
		}
		m.markStageFiltered(ctx, c.alert, classifyErrorStage(err), err.Error())
		return
	}
	// scoring: normalize whatever the scorer returned (idempotent for the router)
	normalized := ai.NormalizeClassifyResult(*result, c.alert.Title)
	result = &normalized

	meta := map[string]any{
		"stage":           "stage3_classified",
		"best_similarity": c.similarity,
		"auto_scored":     true,
		"reasoning":       result.Reasoning,
		"awareness_level": result.AwarenessLevel,
		// scoring: taxonomy context
		"intent_tags":   result.IntentTags,
		"sentiment":     result.Sentiment,
		"post_type":     result.PostType,
		"matches_skips": result.MatchesSkips,
		"author_role":   result.AuthorRole,
		"rubric":        ScoringRubric,
		"rules":         sc.RulesStamp, // the learned rule set it was scored under
	}
	if result.Ask != "" { // demand: what the author is asking for
		meta["ask"] = result.Ask
	}
	if result.OpenNeed != "" { // what is still open for the author, and why now
		meta["open_need"] = result.OpenNeed
	}
	if result.WhyNow != "" {
		meta["why_now"] = result.WhyNow
	}
	if len(result.Facts) > 0 { // what the post states about its author (lead facts)
		meta["facts"] = result.Facts
	}

	// Update mention with classification + awareness level
	if _, err := m.q.UpdateMentionScoring(ctx, database.UpdateMentionScoringParams{
		ID:                    c.alert.ID,
		WorkspaceID:           c.alert.WorkspaceID,
		Intent:                database.NullIntentType{IntentType: database.IntentType(result.Intent), Valid: true},
		ConversionProbability: pgtype.Float4{Float32: float32(result.ConversionProbability), Valid: true},
		RelevanceScore:        pgtype.Float4{Float32: float32(result.RelevanceScore), Valid: true},
		ScoringMetadata:       jsonBytes(meta),
		AwarenessLevel:        pgtype.Text{String: result.AwarenessLevel, Valid: result.AwarenessLevel != ""},
	}); err != nil {
		m.logger.Error().Err(err).Str("mention_id", c.alert.ID).Msg("scorer: failed to persist classification")
		if verdictsOnly(ctx) {
			return // not stamped: the next request tries it again
		}
	} else {
		tallyOf(ctx).verdict()
		if !qualifiesAsLead(result.RelevanceScore, leadMin, result.Intent) {
			m.demoted(ctx, c.alert)
		}
	}

	m.storeIntentTags(ctx, c.alert.WorkspaceID, c.alert.ID, result) // scoring
	// Before the leads re-score's early return, so that re-score also fills
	// in (free) the verdict of a strong lead judged before verdicts existed.
	m.leadVerdict(ctx, c.alert, result, leadMin)
	if verdictsOnly(ctx) {
		return
	}
	m.publishMentionScored(ctx, c.alert, result)

	// Stage 4: Lead qualification (inline unless async qualifier consumer is enabled)
	if !m.qualifierAsync && qualifiesAsLead(result.RelevanceScore, leadMin, result.Intent) {
		m.qualifyAsLead(ctx, c.alert, result)
	}
	m.runWorkflows(ctx, c.alert, result)
	m.autoDraft(ctx, c.alert, result, leadMin) // after workflows: one of them may have drafted already
}

// runWorkflows runs the workspace's real-time workflows inline, unless the
// streams pipeline is on (publishWorkflowTrigger hands the lead to its consumer).
func (m *Monitor) runWorkflows(ctx context.Context, a mentionAlert, r *ai.ClassifyResult) {
	if m.workflows == nil || (m.streamsEnabled && m.eventPublisher != nil) {
		return
	}
	m.workflows.Run(ctx, workflow.Lead{
		MentionID: a.ID, WorkspaceID: a.WorkspaceID, Platform: a.Platform, Keyword: a.Keyword,
		Title: a.Title, Content: a.Content, URL: a.URL, Author: a.Author,
		Intent: r.Intent, IntentTags: r.IntentTags, Score: r.RelevanceScore,
	})
}

// classifyErrorStage: the backfill retries "stage3_classification_error" every
// tick, which is right for an outage but loops forever on a refusal (the same
// post is refused every time, two paid calls per post every 5 minutes).
func classifyErrorStage(err error) string {
	if errors.Is(err, ai.ErrRefused) {
		return "stage3_refused"
	}
	return "stage3_classification_error"
}

// leadScoreThreshold is the balanced lead line: a workspace's strictness can
// move it for posts, never for company signals (database.LeadLine), which is
// why hiring and prospect scores build on it directly.
const leadScoreThreshold = database.LeadMinScore

// leadLine is the workspace's lead line for posts. The scorer and the
// qualifier only ever see posts: company signals are scored and made leads by
// their own path (createCompanyLead) and the re-score skips them. A failed
// read is logged and falls back to the balanced line.
func (m *Monitor) leadLine(ctx context.Context, wsID string) float64 {
	line, err := m.q.LeadMinScoreFor(ctx, wsID)
	if err != nil {
		m.logger.Warn().Err(err).Str("workspace_id", wsID).Msg("scorer: lead strictness unreadable, using the balanced line")
	}
	return line
}

// qualifiesAsLead: scores are product-aware (competitor launches score 0-3),
// so minScore (the workspace's line, 6 by default) or more with buying-type
// intent is a real prospect. comparison counts: someone weighing options is
// shopping.
func qualifiesAsLead(score, minScore float64, intent string) bool {
	if score < minScore {
		return false
	}
	switch database.IntentType(intent) {
	case database.IntentTypeBuySignal, database.IntentTypeRecommendationAsk,
		database.IntentTypeComplaint, database.IntentTypeComparison:
		return true
	}
	return false
}

// scoringConcurrency bounds parallel LLM calls per scoring batch.
// ponytail: fixed at 4 (safe under typical provider rate limits). Make it a
// config knob if a provider throttles or a faster plan allows more.
const scoringConcurrency = 4

// forEachConcurrent calls fn(0..n-1) with at most scoringConcurrency in flight
// and returns when all are done. Stops launching new work once ctx is cancelled.
// The first call runs alone: a batch's calls share the workspace's cached
// prompt prefix, and launched together they all miss and all pay to write it
// (seen in prod: 11 writes in 15 filter calls); one call first writes it and
// the rest read it at a tenth of the price.
func (m *Monitor) forEachConcurrent(ctx context.Context, n int, fn func(i int)) {
	sem := make(chan struct{}, scoringConcurrency)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		if ctx.Err() != nil {
			break
		}
		if i == 1 {
			wg.Wait() // the first call has written the cache
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(i int) {
			defer func() {
				// The tick-level recover can't see panics in these goroutines;
				// without this one bad mention would crash the process.
				if r := recover(); r != nil {
					m.logger.Error().Interface("panic", r).Int("index", i).Msg("scorer: recovered from panic in worker")
				}
				<-sem
				wg.Done()
			}()
			fn(i)
		}(i)
	}
	wg.Wait()
}
