package database

import (
	"context"
	"time"
)

// OverviewLead is a lead waiting for a reply, for the Overview page.
type OverviewLead struct {
	MentionID string    `json:"mention_id"`
	Platform  string    `json:"platform"`
	Author    string    `json:"author"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Score     float64   `json:"score"`
	Why       string    `json:"why"`
	At        time.Time `json:"at"`
	HasDraft  bool      `json:"has_draft"`
}

// ListOverviewLeads returns the best leads posted since `since` that nobody
// has acted on (status new), highest score first; with draftedOnly, only
// those with a draft reply ready. Hand-written.
func (q *Queries) ListOverviewLeads(ctx context.Context, workspaceID string, since time.Time, minScore float64, limit int32, draftedOnly bool) ([]OverviewLead, error) {
	rows, err := q.db.Query(ctx, `
SELECT m.id::text, m.platform::text, COALESCE(m.author_username, ''), LEFT(COALESCE(NULLIF(m.title, ''), m.content), 160), m.url,
       m.relevance_score::float8, LEFT(COALESCE(m.scoring_metadata->>'reasoning', ''), 240),
       COALESCE(m.platform_created_at, m.created_at),
       EXISTS (SELECT 1 FROM replies r WHERE r.mention_id = m.id AND r.status = 'draft')
FROM mentions m
WHERE m.workspace_id = $1 AND COALESCE(m.platform_created_at, m.created_at) >= $2 AND m.status = 'new' AND m.relevance_score >= $3
  AND `+leadRowSQL("m.")+`
  AND (NOT $5 OR EXISTS (SELECT 1 FROM replies r WHERE r.mention_id = m.id AND r.status = 'draft'))
ORDER BY m.relevance_score DESC, m.created_at DESC
LIMIT $4`, workspaceID, since, minScore, limit, draftedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OverviewLead
	for rows.Next() {
		var l OverviewLead
		if err := rows.Scan(&l.MentionID, &l.Platform, &l.Author, &l.Title, &l.URL, &l.Score, &l.Why, &l.At, &l.HasDraft); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// PeopleMinScore is the lowest score a "people worth knowing" post can have.
// Below it the scorer means off-topic or a story already handled.
const PeopleMinScore = 3.5

// ListPeopleToKnow returns authors the scorer judged to be the workspace's
// buyers (author_role "buyer") whose posts sit below the lead line because
// nothing is open for them yet: an agency sharing how it works, an operator
// with an opinion. One post per author, highest score first. Hand-written.
func (q *Queries) ListPeopleToKnow(ctx context.Context, workspaceID string, since time.Time, minScore float64, limit int32) ([]OverviewLead, error) {
	rows, err := q.db.Query(ctx, `
SELECT id, platform, author, title, url, score, why, at FROM (
  SELECT DISTINCT ON (COALESCE(NULLIF(lower(m.author_username), ''), m.id::text))
         m.id::text AS id, m.platform::text AS platform, COALESCE(m.author_username, '') AS author,
         LEFT(COALESCE(NULLIF(m.title, ''), m.content), 160) AS title, m.url,
         m.relevance_score::float8 AS score, LEFT(COALESCE(m.scoring_metadata->>'reasoning', ''), 240) AS why,
         COALESCE(m.platform_created_at, m.created_at) AS at
  FROM mentions m
  WHERE m.workspace_id = $1 AND COALESCE(m.platform_created_at, m.created_at) >= $2 AND m.status = 'new'
    AND m.scoring_metadata->>'stage' = 'stage3_classified' AND m.scoring_metadata->>'author_role' = 'buyer'
    AND m.relevance_score >= $5 AND m.relevance_score < $3
  ORDER BY COALESCE(NULLIF(lower(m.author_username), ''), m.id::text), m.relevance_score DESC
) p
ORDER BY score DESC, at DESC
LIMIT $4`, workspaceID, since, minScore, limit, PeopleMinScore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OverviewLead
	for rows.Next() {
		var l OverviewLead
		if err := rows.Scan(&l.MentionID, &l.Platform, &l.Author, &l.Title, &l.URL, &l.Score, &l.Why, &l.At); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CountOverviewWaiting counts the leads ListOverviewLeads draws from (all of
// them, not just the shown ones) and how many have a draft ready.
func (q *Queries) CountOverviewWaiting(ctx context.Context, workspaceID string, since time.Time, minScore float64) (waiting, drafted int, err error) {
	err = q.db.QueryRow(ctx, `
SELECT count(*)::int,
       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM replies r WHERE r.mention_id = m.id AND r.status = 'draft'))::int
FROM mentions m
WHERE m.workspace_id = $1 AND COALESCE(m.platform_created_at, m.created_at) >= $2 AND m.status = 'new' AND m.relevance_score >= $3
  AND `+leadRowSQL("m.")+``,
		workspaceID, since, minScore).Scan(&waiting, &drafted)
	return waiting, drafted, err
}

// OverviewFunnel is the week's results, step by step, over the posts written
// since `since` (the date the Leads list and "Reply to these today" use):
// found (not spam or archived), worth replying (a lead by the Leads queue's
// rule, IsLead), people (the distinct authors of those), reply ready (a lead
// nobody acted on with a draft waiting, as in ListOverviewLeads) and replied
// (the replied queue's rule: marked replied or a reply posted).
type OverviewFunnel struct {
	Found         int `json:"found"`
	WorthReplying int `json:"worth_replying"`
	People        int `json:"people"`
	ReplyReady    int `json:"reply_ready"`
	Replied       int `json:"replied"`
}

// CountOverviewFunnel counts the OverviewFunnel steps. minScore is the
// workspace's lead line, as for ListOverviewLeads. Hand-written.
func (q *Queries) CountOverviewFunnel(ctx context.Context, workspaceID string, since time.Time, minScore float64) (OverviewFunnel, error) {
	var f OverviewFunnel
	err := q.db.QueryRow(ctx, `
WITH m AS (
  SELECT m.status, COALESCE(NULLIF(lower(m.author_username), ''), m.id::text) AS who,
         m.status NOT IN ('spam', 'archived') AND m.relevance_score >= $3 AND `+leadRowSQL("m.")+` AS lead,
         EXISTS (SELECT 1 FROM replies r WHERE r.mention_id = m.id AND r.status = 'draft') AS drafted,
         EXISTS (SELECT 1 FROM replies r WHERE r.mention_id = m.id AND r.status = 'posted') AS posted
  FROM mentions m
  WHERE m.workspace_id = $1 AND COALESCE(m.platform_created_at, m.created_at) >= $2 AND m.status NOT IN ('spam', 'archived')
)
SELECT count(*)::int,
       count(*) FILTER (WHERE lead)::int,
       count(DISTINCT who) FILTER (WHERE lead)::int,
       count(*) FILTER (WHERE lead AND status = 'new' AND drafted)::int,
       count(*) FILTER (WHERE status = 'replied' OR posted)::int
FROM m`, workspaceID, since, minScore).Scan(&f.Found, &f.WorthReplying, &f.People, &f.ReplyReady, &f.Replied)
	return f, err
}

// SourceYield is how many posts a platform brought in a window and how many
// of them were leads.
type SourceYield struct {
	Platform string `json:"platform"`
	Posts    int    `json:"posts"`
	Leads    int    `json:"leads"`
}

// ListSourceYield counts posts and leads per platform stored since `since`,
// most posts first. A lead voted away (spam, archived) is not counted.
// Hand-written.
func (q *Queries) ListSourceYield(ctx context.Context, workspaceID string, since time.Time, minScore float64) ([]SourceYield, error) {
	rows, err := q.db.Query(ctx, `
SELECT platform::text, count(*)::int,
       count(*) FILTER (WHERE relevance_score >= $3 AND status NOT IN ('spam', 'archived'))::int
FROM mentions WHERE workspace_id = $1 AND created_at >= $2
GROUP BY platform ORDER BY count(*) DESC`, workspaceID, since, minScore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SourceYield
	for rows.Next() {
		var s SourceYield
		if err := rows.Scan(&s.Platform, &s.Posts, &s.Leads); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// IdleKeyword is an active keyword with no lead in the window.
type IdleKeyword struct {
	ID    string `json:"id"`
	Term  string `json:"term"`
	Posts int    `json:"posts"`
}

// ListIdleKeywords returns active keywords created before `olderThan` that
// found no lead since `since`, the ones pulling the most posts (noise)
// first. Hand-written.
func (q *Queries) ListIdleKeywords(ctx context.Context, workspaceID string, since, olderThan time.Time, minScore float64) ([]IdleKeyword, error) {
	rows, err := q.db.Query(ctx, `
SELECT k.id::text, k.term, count(m.id)::int
FROM keywords k
LEFT JOIN mentions m ON m.workspace_id = k.workspace_id AND m.created_at >= $2
     AND (m.keyword_id = k.id OR k.term = ANY(m.keyword_matches))
WHERE k.workspace_id = $1 AND k.is_active AND k.created_at < $4
GROUP BY k.id, k.term
HAVING count(m.id) FILTER (WHERE m.relevance_score >= $3 AND m.status NOT IN ('spam', 'archived')) = 0
ORDER BY count(m.id) DESC, k.term`, workspaceID, since, minScore, olderThan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IdleKeyword
	for rows.Next() {
		var k IdleKeyword
		if err := rows.Scan(&k.ID, &k.Term, &k.Posts); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// CountReplied30d counts the posts written in the last 30 days that you
// answered, by the replied queue's rule (repliedPredicate): marked replied or
// a reply posted. Today's "You replied" counts the same thing over a week.
// Hand-written.
func (q *Queries) CountReplied30d(ctx context.Context, workspaceID string) (int32, error) {
	var n int32
	err := q.db.QueryRow(ctx, `
SELECT count(*)::int FROM mentions
WHERE workspace_id = $1 AND COALESCE(platform_created_at, created_at) >= NOW() - INTERVAL '30 days'
  AND `+repliedPredicate(), workspaceID).Scan(&n)
	return n, err
}
