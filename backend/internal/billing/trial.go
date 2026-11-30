package billing

import (
	"context"
	"fmt"
	"time"

	"leadecho/internal/database"
)

// Free trial: every new hosted sign-up gets Pro, paid data included, for
// TrialDays with no card. It then drops to Free unless they bought a plan.
const (
	TrialDays = 7
	TrialPlan = "pro"
	// TrialCredits caps what one trial can cost (~$0.0035 per post scored,
	// ~$0.001 per paid search), since anyone with an email can sign up.
	TrialCredits = 2000
)

// StartTrial gives a just-created workspace the trial. A no-op when billing
// isn't enforced (self-host is unlimited anyway) or the workspace already
// had a plan or a trial.
func (c *Credits) StartTrial(ctx context.Context, wsID string) error {
	if !c.Enforced() {
		return nil
	}
	plan, _ := PlanByID(TrialPlan)
	ends := time.Now().Add(TrialDays * 24 * time.Hour)
	if _, err := c.q.StartTrial(ctx, wsID, plan.ID, int32(plan.KeywordLimit), TrialCredits, ends); err != nil {
		return fmt.Errorf("start trial: %w", err)
	}
	return nil
}

// ExpireTrials moves every trial past its end back to Free: no paid data,
// Free's keyword limit (the keywords with the most leads stay on) and at
// most Free's credits.
func (c *Credits) ExpireTrials(ctx context.Context) ([]database.ExpiredTrial, error) {
	if c == nil || c.q == nil {
		return nil, nil
	}
	free, _ := PlanByID("free")
	out, err := c.q.ExpireTrials(ctx, int32(free.KeywordLimit), int32(free.MonthlyCredits))
	if err != nil {
		return nil, fmt.Errorf("expire trials: %w", err)
	}
	return out, nil
}
