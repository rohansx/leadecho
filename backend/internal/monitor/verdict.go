package monitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"leadecho/internal/ai"
	"leadecho/internal/billing"
	"leadecho/internal/database"
)

// Lead verdicts: a strong lead (7+) arrives with "is this worth my time?"
// answered, so the Inbox shows it first and nobody has to ask the assistant.

// LeadVerdicter judges one lead (*llm.Router).
type LeadVerdicter interface {
	LeadVerdict(ctx context.Context, workspaceID string, in ai.VerdictInput) (*ai.Verdict, error)
}

// SetLeadVerdicter turns verdicts on.
func (m *Monitor) SetLeadVerdicter(v LeadVerdicter) { m.verdicter = v }

// verdictMinScore: the same line as auto-drafts.
const verdictMinScore = autoDraftMinScore

// leadVerdict judges a lead just scored 7 or more, once: it costs the
// customer billing.CostChat, like asking the assistant once. An operator's
// re-score is free for the customer: it fills in a missing verdict without
// charging, and clears one from a lead it drops under 7. Best effort: the
// lead stands without it.
func (m *Monitor) leadVerdict(ctx context.Context, a mentionAlert, r *ai.ClassifyResult, leadMin float64) {
	if m.verdicter == nil || r == nil {
		return
	}
	strong := r.RelevanceScore >= verdictMinScore && qualifiesAsLead(r.RelevanceScore, leadMin, r.Intent)
	rescore := operatorRescore(ctx)
	if !strong && !rescore {
		return
	}
	mention, err := m.q.GetMention(ctx, database.GetMentionParams{ID: a.ID, WorkspaceID: a.WorkspaceID})
	if err != nil {
		m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("verdict: load lead")
		return
	}
	judged := hasVerdict(mention.PlatformMetadata)
	if !strong {
		// A re-score dropped it under 7: a "Reply now" left behind would be stale.
		if judged {
			if err := m.q.ClearMentionVerdict(ctx, a.WorkspaceID, a.ID); err != nil {
				m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("verdict: clear stale")
			}
		}
		return
	}
	if judged {
		return // judged once; a post scored again is never charged again
	}
	if !rescore {
		if err := m.credits.Spend(ctx, a.WorkspaceID, billing.CostChat, billing.ReasonVerdict); err != nil {
			if !errors.Is(err, billing.ErrNoCredits) {
				m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("verdict: spend credits")
			}
			return // the lead stands without a verdict
		}
	}
	in := ai.VerdictInput{
		Platform: a.Platform, Title: a.Title, Content: a.Content, Score: r.RelevanceScore, Reason: r.Reasoning,
		AuthorRole: r.AuthorRole, OpenNeed: r.OpenNeed, Comments: commentCount(mention.EngagementMetrics),
		Age: postAge(mention.PlatformCreatedAt.Time, mention.PlatformCreatedAt.Valid, time.Now()),
	}
	if bp, err := m.q.GetBrandProfile(ctx, a.WorkspaceID); err == nil {
		in.Product = bp.Product + ": " + bp.Overview
	}
	v, err := m.verdicter.LeadVerdict(ctx, a.WorkspaceID, in)
	if err == nil {
		var raw []byte
		if raw, err = json.Marshal(v); err == nil {
			err = m.q.SetMentionVerdict(ctx, a.WorkspaceID, a.ID, raw)
		}
	}
	if err != nil {
		if !rescore {
			// Refund even when the scan's context was cancelled mid-call.
			m.credits.Refund(context.WithoutCancel(ctx), a.WorkspaceID, billing.CostChat, billing.ReasonVerdict)
		}
		m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("verdict failed")
	}
}

func hasVerdict(platformMeta []byte) bool {
	var meta struct {
		Verdict json.RawMessage `json:"verdict"`
	}
	return json.Unmarshal(platformMeta, &meta) == nil && len(meta.Verdict) > 0 && string(meta.Verdict) != "null"
}

// commentCount reads the reply count each crawler stores under its own key.
func commentCount(engagement []byte) int {
	var e map[string]any
	if json.Unmarshal(engagement, &e) != nil {
		return 0
	}
	for _, k := range []string{"num_comments", "comments", "replies"} {
		if n, ok := e[k].(float64); ok {
			return int(n)
		}
	}
	return 0
}

// postAge says how long ago a post was written, coarsely ("3 hours", "2 days").
func postAge(at time.Time, known bool, now time.Time) string {
	if !known || at.IsZero() {
		return ""
	}
	d := now.Sub(at)
	switch {
	case d < time.Hour:
		return "under an hour"
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
}
