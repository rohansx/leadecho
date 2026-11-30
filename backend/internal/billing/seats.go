package billing

import "context"

// SeatLimit is how many people the workspace's plan allows (members plus
// pending invites) and the plan id. 0 means unlimited: self-host, where
// credits aren't enforced.
func (c *Credits) SeatLimit(ctx context.Context, wsID string) (int, string, error) {
	if !c.Enforced() {
		return 0, "", nil
	}
	st, err := c.q.GetBillingState(ctx, wsID)
	if err != nil {
		return 0, "", err
	}
	plan, ok := PlanByID(st.Plan)
	if !ok {
		plan, _ = PlanByID("free")
	}
	return plan.Seats, plan.ID, nil
}
