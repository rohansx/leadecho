package monitor

import (
	"context"

	"leadecho/internal/ai"
	"leadecho/internal/database"
)

// Auto-drafts: a strong post lead used to wait for someone to click "Draft
// reply" (the best one waited four days). It now arrives with its draft.

// autoDraftMinScore is the score from which a post lead is drafted unasked.
const autoDraftMinScore = 7.0

// AutoDrafter writes a reply draft nobody asked for (*reply.Drafter): free
// for the customer, capped per workspace per day, once per lead.
type AutoDrafter interface {
	AutoDraft(ctx context.Context, wsID, mentionID string) (bool, error)
}

// SetAutoDrafter turns auto-drafts on.
func (m *Monitor) SetAutoDrafter(d AutoDrafter) { m.autoDrafter = d }

// autoDraftable: a lead by the Leads tab's own rule (at the workspace's
// leadMin), scored 7 or more, whose author is a buyer. An unknown role is not
// enough: a reply written to a candidate or a vendor is worse than none.
func autoDraftable(r *ai.ClassifyResult, leadMin float64) bool {
	return r != nil && r.RelevanceScore >= autoDraftMinScore && qualifiesAsLead(r.RelevanceScore, leadMin, r.Intent) && r.AuthorRole == "buyer"
}

// autoDraft drafts the reply for a post that was just scored (or re-scored)
// as a strong lead. Best effort: the lead stands without it. Never on Hacker
// News: its moderators kill comments that read as AI-written, so a draft
// there is only drafted when the customer asks for one.
func (m *Monitor) autoDraft(ctx context.Context, a mentionAlert, r *ai.ClassifyResult, leadMin float64) {
	if m.autoDrafter == nil || a.Platform == string(database.PlatformTypeHackernews) || !autoDraftable(r, leadMin) {
		return
	}
	drafted, err := m.autoDrafter.AutoDraft(ctx, a.WorkspaceID, a.ID)
	if err != nil {
		m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("auto-draft failed")
		return
	}
	if drafted {
		m.logger.Info().Str("mention_id", a.ID).Float64("score", r.RelevanceScore).Msg("auto-draft: reply drafted")
	}
}
