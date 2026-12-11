package database

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DB-backed: the default inbox queue lists the best lead first whether or not
// it has a draft, leaves out what the customer archived and what has gone
// stale (still reachable under "older"), and its counts say the same.
func TestActionRequiredQueueDB(t *testing.T) {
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
	if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('aq-'||gen_random_uuid(), 'aq', 'aq-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws)

	// add stores a buy-signal lead posted `posted` days ago (-1: no post
	// time) and found `found` days ago.
	add := func(pid, status string, score float64, posted, found int, platformMeta string, draft bool) {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `
INSERT INTO mentions (workspace_id, platform, platform_id, url, content, status, intent, relevance_score, platform_metadata,
                      platform_created_at, created_at, engagement_metrics, keyword_matches)
VALUES ($1, 'linkedin', $2, 'https://x/'||$2, 'a lead', $3::mention_status, 'buy_signal', $4, $5::jsonb,
        CASE WHEN $6 < 0 THEN NULL ELSE now() - make_interval(days => $6, mins => 5) END,
        now() - make_interval(days => $7, mins => 5), '{}', '{}')
RETURNING id::text`, ws, pid, status, score, platformMeta, posted, found).Scan(&id); err != nil {
			t.Fatalf("insert %s: %v", pid, err)
		}
		if draft {
			if _, err := pool.Exec(ctx, `INSERT INTO replies (mention_id, workspace_id, content) VALUES ($1, $2, 'hi')`, id, ws); err != nil {
				t.Fatalf("draft for %s: %v", pid, err)
			}
		}
	}
	const post, hiring = `{}`, `{"signal":"hiring"}`
	add("drafted-low", "new", 6.5, 1, 1, hiring, true)
	add("best", "new", 8.5, 2, 2, post, false)
	add("same-score-newer", "new", 6.5, 0, 0, post, false)
	add("archived-drafted", "archived", 7.5, 1, 1, post, true) // dismissed by the customer
	add("old-post", "new", 9.0, 8, 1, post, true)              // posts go stale after 7 days
	add("fresh-posting", "new", 7.5, 9, 9, hiring, true)       // company signals after 10
	add("old-posting", "new", 7.5, 11, 1, hiring, true)        //
	add("found-long-ago", "new", 7.0, -1, 8, post, false)      // no post time: the found time counts
	add("found-recently", "new", 7.0, -1, 3, post, false)      //
	add("spam-flagged", "spam", 9.5, 0, 0, `{}`, false)        //
	add("old-archived", "archived", 9.0, 20, 20, post, true)   // archived stays out of "older" too

	q := New(pool)
	list := func(kind string) []string {
		t.Helper()
		p := ListMentionsComposedParams{WorkspaceID: ws, Queue: "action_required", ActionKind: kind, Lim: 50}
		rows, err := q.ListMentionsComposed(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		total, err := q.CountMentionsComposed(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		if int(total) != len(rows) {
			t.Fatalf("%q: total %d, listed %d", kind, total, len(rows))
		}
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.PlatformID
		}
		return ids
	}
	same := func(name string, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
	}

	queue := list("")
	same("default queue", queue, []string{"best", "fresh-posting", "found-recently", "same-score-newer", "drafted-low"})
	older := list("older")
	same("older", older, []string{"old-post", "old-posting", "found-long-ago"})
	ready, needsDraft := list("ready_to_send"), list("needs_draft")
	same("ready to send", ready, []string{"fresh-posting", "drafted-low"})
	same("needs draft", needsDraft, []string{"best", "found-recently", "same-score-newer"})

	// Hiring signals share a score and often a posting date. Read a page at
	// a time, every lead must still come up exactly once.
	for _, pid := range []string{"tie-a", "tie-b", "tie-c", "tie-d", "tie-e", "tie-f"} {
		add(pid, "new", 7.5, 9, 9, hiring, true)
	}
	if _, err := pool.Exec(ctx, `UPDATE mentions SET platform_created_at = date_trunc('day', now()) - interval '3 days' WHERE workspace_id = $1 AND relevance_score = 7.5 AND status = 'new' AND platform_metadata->>'signal' = 'hiring' AND platform_created_at > now() - interval '10 days'`, ws); err != nil {
		t.Fatal(err)
	}
	whole := list("")
	for off := range whole {
		page, err := q.ListMentionsComposed(ctx, ListMentionsComposedParams{WorkspaceID: ws, Queue: "action_required", Lim: 1, Off: int32(off)})
		if err != nil || len(page) != 1 || page[0].PlatformID != whole[off] {
			t.Fatalf("page %d = %d rows (%v), want %s as in the whole list %v", off, len(page), err, whole[off], whole)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM mentions WHERE workspace_id = $1 AND platform_id LIKE 'tie-%'`, ws); err != nil {
		t.Fatal(err)
	}

	counts, err := q.CountMentionsByQueue(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range counts {
		if c.Queue == "action_required" && int(c.Count) != len(queue) {
			t.Fatalf("queue count = %d, the queue lists %d", c.Count, len(queue))
		}
	}
	sub, err := q.CountActionSubcounts(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	if int(sub.ReadyToSend) != len(ready) || int(sub.NeedsDraft) != len(needsDraft) || sub.NeedsReview != 0 || int(sub.Older) != len(older) {
		t.Fatalf("subcounts = %+v, want %d ready, %d needing a draft, %d older", sub, len(ready), len(needsDraft), len(older))
	}
}

// DB-backed: "replied" lists what the customer answered (marked replied or a
// reply posted, archived included, spam not); "won" lists converted leads.
func TestRepliedAndWonQueuesDB(t *testing.T) {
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
	if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('rw-'||gen_random_uuid(), 'rw', 'rw-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws)

	add := func(pid, status, reply, stage string) {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `
INSERT INTO mentions (workspace_id, platform, platform_id, url, content, status, engagement_metrics, keyword_matches)
VALUES ($1, 'reddit', $2, 'https://x/'||$2, 'a post', $3::mention_status, '{}', '{}') RETURNING id::text`, ws, pid, status).Scan(&id); err != nil {
			t.Fatalf("insert %s: %v", pid, err)
		}
		if reply != "" {
			if _, err := pool.Exec(ctx, `INSERT INTO replies (mention_id, workspace_id, content, status) VALUES ($1, $2, 'hi', $3::reply_status)`, id, ws, reply); err != nil {
				t.Fatalf("reply for %s: %v", pid, err)
			}
		}
		if stage != "" {
			if _, err := pool.Exec(ctx, `INSERT INTO leads (workspace_id, mention_id, stage) VALUES ($1, $2, $3::lead_stage)`, ws, id, stage); err != nil {
				t.Fatalf("lead for %s: %v", pid, err)
			}
		}
	}
	add("marked", "replied", "", "")
	add("posted", "new", "posted", "")
	add("posted-archived", "archived", "posted", "converted")
	add("drafted", "new", "draft", "")
	add("spam-replied", "spam", "", "")
	add("engaged", "new", "", "engaged")

	q := New(pool)
	ids := func(queue string) []string {
		t.Helper()
		rows, err := q.ListMentionsComposed(ctx, ListMentionsComposedParams{WorkspaceID: ws, Queue: queue, Lim: 50})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(rows))
		for i, r := range rows {
			out[i] = r.PlatformID
		}
		slices.Sort(out)
		return out
	}
	if got := ids("replied"); !slices.Equal(got, []string{"marked", "posted", "posted-archived"}) {
		t.Fatalf("replied = %v", got)
	}
	if got := ids("won"); !slices.Equal(got, []string{"posted-archived"}) {
		t.Fatalf("won = %v", got)
	}
	counts, err := q.CountMentionsByQueue(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range counts {
		if (c.Queue == "replied" && c.Count != 3) || (c.Queue == "won" && c.Count != 1) {
			t.Fatalf("count %s = %d", c.Queue, c.Count)
		}
	}

	// A lead you marked replied leaves the Leads queue even with its draft still there.
	for _, m := range []struct{ pid, status string }{{"lead-open", "new"}, {"lead-done", "replied"}} {
		var id string
		if err := pool.QueryRow(ctx, `
INSERT INTO mentions (workspace_id, platform, platform_id, url, content, status, relevance_score, intent, engagement_metrics, keyword_matches)
VALUES ($1, 'reddit', $2, 'https://x/'||$2, 'a post', $3::mention_status, 9, 'buy_signal', '{}', '{}') RETURNING id::text`, ws, m.pid, m.status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO replies (mention_id, workspace_id, content, status) VALUES ($1, $2, 'hi', 'draft')`, id, ws); err != nil {
			t.Fatal(err)
		}
	}
	if got := ids("action_required"); !slices.Equal(got, []string{"lead-open"}) {
		t.Fatalf("action_required = %v", got)
	}
	sub, err := q.CountActionSubcounts(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	if sub.ReadyToSend != 1 {
		t.Fatalf("ready_to_send = %d", sub.ReadyToSend)
	}
}
