package monitor

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"leadecho/internal/ai"
	"leadecho/internal/database"
)

type fakeVerdicter struct{ calls int }

func (f *fakeVerdicter) LeadVerdict(_ context.Context, _ string, in ai.VerdictInput) (*ai.Verdict, error) {
	f.calls++
	return &ai.Verdict{Call: "buyer", Headline: "A founder asking for " + in.Platform, Reasons: []string{"asks now"}, GeneratedAt: time.Now()}, nil
}

// DB-backed: a 7+ lead gets a stored verdict; a weaker one does not; an
// operator's re-score fills in a missing verdict but never redoes one.
func TestLeadVerdictDB(t *testing.T) {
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
	var ws string
	if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('vd-'||gen_random_uuid(), 'vd', 'vd-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws) //nolint:errcheck
	add := func(pid string) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO mentions (workspace_id, platform, platform_id, url, content, engagement_metrics, platform_created_at)
VALUES ($1, 'reddit', $2, 'https://x/'||$2, 'How do I find my first customers?', '{"num_comments": 4}', now() - interval '3 hours') RETURNING id::text`, ws, pid).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	stored := func(id string) bool {
		var meta []byte
		if err := pool.QueryRow(ctx, `SELECT platform_metadata FROM mentions WHERE id = $1`, id).Scan(&meta); err != nil {
			t.Fatal(err)
		}
		return hasVerdict(meta)
	}
	fv := &fakeVerdicter{}
	m := &Monitor{q: database.New(pool), logger: zerolog.Nop(), verdicter: fv}
	strong, weak := add("strong"), add("weak")
	res := func(score float64) *ai.ClassifyResult {
		return &ai.ClassifyResult{RelevanceScore: score, Intent: "buy_signal", AuthorRole: "buyer"}
	}

	m.leadVerdict(ctx, mentionAlert{ID: strong, WorkspaceID: ws, Platform: "reddit"}, res(8), database.LeadMinScore)
	m.leadVerdict(ctx, mentionAlert{ID: weak, WorkspaceID: ws, Platform: "reddit"}, res(6.5), database.LeadMinScore)
	if !stored(strong) || stored(weak) || fv.calls != 1 {
		t.Fatalf("strong stored %v, weak stored %v, calls %d; want only the 7+ lead judged", stored(strong), stored(weak), fv.calls)
	}

	rescore := withForcedScan(ctx, ScanRescore)
	m.leadVerdict(rescore, mentionAlert{ID: strong, WorkspaceID: ws, Platform: "reddit"}, res(8), database.LeadMinScore)
	if fv.calls != 1 {
		t.Fatalf("a re-score redid an existing verdict (%d calls)", fv.calls)
	}
	m.leadVerdict(rescore, mentionAlert{ID: weak, WorkspaceID: ws, Platform: "reddit"}, res(7.5), database.LeadMinScore)
	if fv.calls != 2 || !stored(weak) {
		t.Fatalf("a re-score did not fill in a missing verdict (calls %d)", fv.calls)
	}

	// A post scored again outside a re-score is not judged (or charged) twice.
	m.leadVerdict(ctx, mentionAlert{ID: strong, WorkspaceID: ws, Platform: "reddit"}, res(9), database.LeadMinScore)
	if fv.calls != 2 {
		t.Fatalf("an existing verdict was redone on a normal scan (%d calls)", fv.calls)
	}
	// A re-score that drops the lead under 7 clears its verdict, so no stale "Reply now".
	m.leadVerdict(rescore, mentionAlert{ID: weak, WorkspaceID: ws, Platform: "reddit"}, res(5), database.LeadMinScore)
	if stored(weak) {
		t.Fatal("a verdict survived the lead dropping under 7")
	}

	var meta struct {
		Verdict ai.Verdict `json:"verdict"`
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT platform_metadata FROM mentions WHERE id = $1`, strong).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil || meta.Verdict.Call != "buyer" {
		t.Fatalf("stored verdict = %s (%v)", raw, err)
	}
}

func TestVerdictHelpers(t *testing.T) {
	if commentCount([]byte(`{"num_comments":4}`)) != 4 || commentCount([]byte(`{"comments":2}`)) != 2 || commentCount(nil) != 0 {
		t.Error("commentCount")
	}
	now := time.Now()
	if postAge(now.Add(-3*time.Hour), true, now) != "3 hours" || postAge(now.Add(-72*time.Hour), true, now) != "3 days" || postAge(now, false, now) != "" {
		t.Error("postAge")
	}
}
