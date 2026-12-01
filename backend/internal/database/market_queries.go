package database

import (
	"context"
	"time"
)

// Market talk: posts the noise filter labelled as a competitor promoting
// itself or a retelling of a news story (platform_metadata.market). They are
// not leads, but they show what the market is saying. Hand-written.

// SetMentionMarket stores the filter's market label as platform_metadata.market,
// which re-scoring does not overwrite; an empty kind removes it.
func (q *Queries) SetMentionMarket(ctx context.Context, workspaceID, mentionID, kind, who, story string) error {
	if kind == "" {
		_, err := q.db.Exec(ctx, `UPDATE mentions SET platform_metadata = platform_metadata - 'market'
WHERE id = $1 AND workspace_id = $2 AND platform_metadata ? 'market'`, mentionID, workspaceID)
		return err
	}
	_, err := q.db.Exec(ctx, `
UPDATE mentions
SET platform_metadata = COALESCE(platform_metadata, '{}'::jsonb) ||
    jsonb_build_object('market', jsonb_strip_nulls(jsonb_build_object('kind', $3::text, 'who', NULLIF($4::text, ''), 'story', NULLIF($5::text, ''))))
WHERE id = $1 AND workspace_id = $2`, mentionID, workspaceID, kind, who, story)
	return err
}

// ListMarketStories returns the news stories named for a workspace since
// `since`, most retold first: the filter reuses these names.
func (q *Queries) ListMarketStories(ctx context.Context, workspaceID string, since time.Time, limit int32) ([]string, error) {
	rows, err := q.db.Query(ctx, `
SELECT min(platform_metadata->'market'->>'story')
FROM mentions
WHERE workspace_id = $1 AND created_at >= $2 AND platform_metadata ? 'market' AND platform_metadata->'market'->>'kind' = 'news'
GROUP BY lower(platform_metadata->'market'->>'story') ORDER BY count(*) DESC, max(created_at) DESC
LIMIT $3`, workspaceID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// MarketPost is one labelled post.
type MarketPost struct {
	MentionID string    `json:"mention_id"`
	Kind      string    `json:"-"`
	Name      string    `json:"-"` // who (competitor) or story (news)
	Platform  string    `json:"platform"`
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	URL       string    `json:"url"`
	At        time.Time `json:"at"`
}

// ListMarketPosts returns the labelled posts found since `since`, newest first.
func (q *Queries) ListMarketPosts(ctx context.Context, workspaceID string, since time.Time, limit int32) ([]MarketPost, error) {
	rows, err := q.db.Query(ctx, `
SELECT m.id::text, m.platform_metadata->'market'->>'kind',
       COALESCE(m.platform_metadata->'market'->>'who', m.platform_metadata->'market'->>'story', ''),
       m.platform::text, COALESCE(m.author_username, ''),
       LEFT(regexp_replace(COALESCE(NULLIF(m.title, '') || ' · ', '') || COALESCE(m.content, ''), '\s+', ' ', 'g'), 280),
       m.url, COALESCE(m.platform_created_at, m.created_at)
FROM mentions m
WHERE m.workspace_id = $1 AND m.created_at >= $2 AND m.platform_metadata ? 'market' AND m.platform_metadata->'market'->>'kind' IN ('competitor', 'news')
  AND m.status NOT IN ('spam', 'archived')
ORDER BY COALESCE(m.platform_created_at, m.created_at) DESC
LIMIT $3`, workspaceID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MarketPost
	for rows.Next() {
		var p MarketPost
		if err := rows.Scan(&p.MentionID, &p.Kind, &p.Name, &p.Platform, &p.Author, &p.Text, &p.URL, &p.At); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
