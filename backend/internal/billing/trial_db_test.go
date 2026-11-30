package billing

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"leadecho/internal/database"
)

// DB-backed: a sign-up gets the trial once; when it ends the workspace is
// back on Free with Free's credits plus top-ups bought and keyword limit, keeping the keyword
// that found leads; a workspace that bought a plan is left alone.
func TestTrialStartAndExpireDB(t *testing.T) {
	dsn := os.Getenv("LEADECHO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("LEADECHO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q := database.New(pool)
	c := New(q, true)

	newWS := func() string {
		var ws string
		if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('tr-'||gen_random_uuid(), 'tr', 'tr-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws) })
		return ws
	}
	ws, paid := newWS(), newWS()
	for _, w := range []string{ws, paid} {
		if err := c.StartTrial(ctx, w); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := q.GetBillingState(ctx, ws)
	if st.Plan != "pro" || st.PlanSource != "trial" || !st.PaidData || st.CreditBalance != TrialCredits || st.KeywordLimit != 50 || !st.PlanRenewsAt.Valid {
		t.Fatalf("trial not started: %+v", st)
	}
	// Spend some, then a second start (a retry, a second sign-in) changes nothing.
	pool.Exec(ctx, `UPDATE workspaces SET credit_balance = 1200 WHERE id = $1`, ws)
	// A bought top-up must survive the end of the trial.
	if _, _, err := c.Grant(ctx, ws, 1000, ReasonTopup, "pay:trial-test"); err != nil {
		t.Fatal(err)
	}
	if ok, err := q.StartTrial(ctx, ws, "pro", 50, TrialCredits, st.PlanRenewsAt.Time); ok || err != nil {
		t.Fatalf("second start: ok=%v err=%v", ok, err)
	}

	// Five active keywords; only the newest found a lead.
	var prof string
	if err := pool.QueryRow(ctx, `INSERT INTO monitoring_profiles (workspace_id, name) VALUES ($1, 'p') RETURNING id`, ws).Scan(&prof); err != nil {
		t.Fatal(err)
	}
	var best string
	for i := 0; i < 5; i++ {
		if err := pool.QueryRow(ctx, `INSERT INTO keywords (workspace_id, term, profile_id, created_at) VALUES ($1, $2, $3, now() - make_interval(mins => $4)) RETURNING id`,
			ws, fmt.Sprint("kw", i), prof, 10-i).Scan(&best); err != nil {
			t.Fatal(err)
		}
	}
	var mention string
	if err := pool.QueryRow(ctx, `INSERT INTO mentions (workspace_id, keyword_id, platform, platform_id, url, content, relevance_score, intent)
		VALUES ($1, $2, 'reddit', 'tr-'||gen_random_uuid(), 'https://reddit.com/x', 'need this', 8, 'buy_signal') RETURNING id`, ws, best).Scan(&mention); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO leads (workspace_id, mention_id, stage) VALUES ($1, $2, 'prospect')`, ws, mention); err != nil {
		t.Fatal(err)
	}

	// The other workspace bought Pro during its trial.
	pool.Exec(ctx, `UPDATE workspaces SET plan_source = 'dodo', plan_renews_at = now() - interval '1 minute' WHERE id = $1`, paid)
	// Not due yet: nothing happens.
	if ended, err := c.ExpireTrials(ctx); err != nil || containsWS(ended, ws) {
		t.Fatalf("expired early: %v %v", ended, err)
	}
	pool.Exec(ctx, `UPDATE workspaces SET plan_renews_at = now() - interval '1 second' WHERE id = $1`, ws)
	ended, err := c.ExpireTrials(ctx)
	if err != nil || !containsWS(ended, ws) || containsWS(ended, paid) {
		t.Fatalf("expire: %v %v", ended, err)
	}
	st, _ = q.GetBillingState(ctx, ws)
	if st.Plan != "free" || st.PlanSource != "free" || st.PaidData || st.CreditBalance != 1300 || st.KeywordLimit != 3 || st.PlanRenewsAt.Valid {
		t.Fatalf("not back on free: %+v", st)
	}
	var active int
	var bestOn bool
	pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE is_active), bool_or(is_active AND id = $2) FROM keywords WHERE workspace_id = $1`, ws, best).Scan(&active, &bestOn)
	if active != 3 || !bestOn {
		t.Fatalf("keywords: %d active, lead keyword on=%v", active, bestOn)
	}
	var delta int
	pool.QueryRow(ctx, `SELECT delta FROM credit_ledger WHERE workspace_id = $1 AND ref = 'trial-end:'||$1::text`, ws).Scan(&delta)
	if delta != -900 {
		t.Fatalf("ledger cut: %d", delta)
	}
	if st, _ := q.GetBillingState(ctx, paid); st.Plan != "pro" || !st.PaidData {
		t.Fatalf("paying workspace was downgraded: %+v", st)
	}
	// Expiry is one-way: no second trial.
	if ok, _ := q.StartTrial(ctx, ws, "pro", 50, TrialCredits, st.PlanRenewsAt.Time); ok {
		t.Fatal("a second trial was granted")
	}
}

func containsWS(ended []database.ExpiredTrial, ws string) bool {
	for _, e := range ended {
		if e.WorkspaceID == ws {
			return true
		}
	}
	return false
}
