package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DB-backed: the Overview's queries on a small fixture.
func TestOverviewQueriesDB(t *testing.T) {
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
	q := New(pool)
	slug := fmt.Sprintf("ov-%d", time.Now().UnixNano())
	ws, err := q.CreateWorkspace(ctx, CreateWorkspaceParams{ClerkOrgID: slug, Name: "Overview test", Slug: slug})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM workspaces WHERE id = $1", ws.ID) //nolint:errcheck
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var prof string
	if err := pool.QueryRow(ctx, `INSERT INTO monitoring_profiles (workspace_id, name, goal) VALUES ($1, 'p', 'find_buyers') RETURNING id`, ws.ID).Scan(&prof); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	var good, noisy, quiet string
	for term, dst := range map[string]*string{"good kw": &good, "noisy kw": &noisy, "quiet kw": &quiet} {
		if err := pool.QueryRow(ctx, `INSERT INTO keywords (workspace_id, profile_id, term, platforms, created_at) VALUES ($1, $2, $3, '{reddit}', $4) RETURNING id`, ws.ID, prof, term, old).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	post := func(pid, kw, platform, status string, score any) string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO mentions (workspace_id, keyword_id, platform, platform_id, url, title, content, status, relevance_score, intent)
VALUES ($1, $2, $3::platform_type, $4, 'https://x/'||$4, 'title '||$4, 'body', $5::mention_status, $6, 'buy_signal') RETURNING id`, ws.ID, kw, platform, pid, status, score).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	best := post("p1", good, "reddit", "new", 9.0)
	post("p2", good, "reddit", "new", 6.5)
	post("p3", good, "reddit", "replied", 8.0) // acted on: not in reply-now
	post("p4", noisy, "devto", "new", 2.0)
	post("p5", noisy, "devto", "new", nil)
	exec(`INSERT INTO replies (mention_id, workspace_id, content, status) VALUES ($1, $2, 'hi', 'draft')`, best, ws.ID)
	post("p6", noisy, "reddit", "archived", 9.5) // voted "not a lead": not counted, keeps noisy idle
	// Found by "good kw" but also matching "quiet kw": quiet is not idle.
	matched := post("p7", good, "reddit", "replied", 7.0)
	exec(`UPDATE mentions SET keyword_matches = ARRAY['good kw', 'quiet kw'] WHERE id = $1`, matched)
	// Stored today, written three weeks ago: not a fresh thread to reply to.
	stale := post("p8", good, "reddit", "new", 9.9)
	exec(`UPDATE mentions SET platform_created_at = now() - interval '21 days' WHERE id = $1`, stale)

	// Only talking about the space: scores high, but nobody asked for anything.
	general := post("p9", good, "reddit", "new", 9.6)
	exec(`UPDATE mentions SET intent = 'general' WHERE id = $1`, general)
	// One person, two posts: one person asked.
	exec(`UPDATE mentions SET author_username = 'sam' WHERE platform_id IN ('p1', 'p2') AND workspace_id = $1`, ws.ID)

	since := time.Now().Add(-7 * 24 * time.Hour)
	leads, err := q.ListOverviewLeads(ctx, ws.ID, since, LeadMinScore, 5, false)
	if err != nil || len(leads) != 2 || leads[0].MentionID != best || !leads[0].HasDraft || leads[1].HasDraft {
		t.Fatalf("reply-now = %+v, %v; want p1 (draft) then p2", leads, err)
	}
	if ready, err := q.ListOverviewLeads(ctx, ws.ID, since, LeadMinScore, 5, true); err != nil || len(ready) != 1 || ready[0].MentionID != best {
		t.Fatalf("ready = %+v, %v; want only p1", ready, err)
	}
	// Found 7 (p6 archived, p8 written three weeks ago); worth replying p1,
	// p2, p3, p7 (p9 asks for nothing) from 3 people (sam wrote p1 and p2);
	// ready p1; replied p3, p7.
	if f, err := q.CountOverviewFunnel(ctx, ws.ID, since, LeadMinScore); err != nil || f != (OverviewFunnel{Found: 7, WorthReplying: 4, People: 3, ReplyReady: 1, Replied: 2}) {
		t.Fatalf("funnel = %+v, %v", f, err)
	}
	if waiting, drafted, err := q.CountOverviewWaiting(ctx, ws.ID, since, LeadMinScore); err != nil || waiting != 2 || drafted != 1 {
		t.Fatalf("waiting %d, drafted %d, %v; want 2 and 1", waiting, drafted, err)
	}
	yield, err := q.ListSourceYield(ctx, ws.ID, since, LeadMinScore)
	if err != nil || len(yield) != 2 {
		t.Fatalf("yield = %+v, %v", yield, err)
	}
	for _, y := range yield {
		if (y.Platform == "reddit" && (y.Posts != 7 || y.Leads != 6)) || (y.Platform == "devto" && (y.Posts != 2 || y.Leads != 0)) {
			t.Errorf("yield %+v", y)
		}
	}
	// People worth knowing: buyers below the lead line, one post per author.
	person := func(pid, author, role string, score float64) string {
		id := post(pid, good, "reddit", "new", score)
		exec(`UPDATE mentions SET author_username = $2, scoring_metadata = jsonb_build_object('stage', 'stage3_classified', 'author_role', $3::text) WHERE id = $1`, id, author, role)
		return id
	}
	agency := person("q1", "agency", "buyer", 4.5)
	person("q2", "Agency", "buyer", 4.0)     // same author, lower: not repeated
	person("q3", "vendor", "non_buyer", 5.0) // not a buyer
	person("q4", "lurker", "buyer", 2.0)     // under PeopleMinScore
	person("q5", "asker", "buyer", 7.0)      // a lead: already in reply-now
	people, err := q.ListPeopleToKnow(ctx, ws.ID, since, LeadMinScore, 5)
	if err != nil || len(people) != 1 || people[0].MentionID != agency {
		t.Fatalf("people = %+v, %v; want only q1", people, err)
	}
	// A keyword added yesterday is still getting its first results.
	exec(`INSERT INTO keywords (workspace_id, profile_id, term, platforms, created_at) VALUES ($1, $2, 'new kw', '{reddit}', now() - interval '1 day')`, ws.ID, prof)
	idle, err := q.ListIdleKeywords(ctx, ws.ID, since, since, LeadMinScore)
	if err != nil || len(idle) != 1 || idle[0].ID != noisy || idle[0].Posts != 3 {
		t.Fatalf("idle = %+v, %v; want only noisy (3 posts, the archived 9.5 not a lead)", idle, err)
	}
}
