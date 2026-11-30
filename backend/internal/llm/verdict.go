package llm

import (
	"context"

	"leadecho/internal/ai"
)

// TaskLeadVerdict judges whether a strong lead is worth replying to (cheap
// tier: one short call).
const TaskLeadVerdict Task = "lead_verdict"

// LeadVerdict runs ai.LeadVerdict on the workspace's routed model.
func (r *Router) LeadVerdict(ctx context.Context, workspaceID string, in ai.VerdictInput) (*ai.Verdict, error) {
	var out *ai.Verdict
	err := r.withChatProvider(ctx, workspaceID, TaskLeadVerdict, func(p ai.Provider) error {
		res, err := ai.LeadVerdict(ctx, p, in)
		out = res
		return err
	})
	return out, err
}
