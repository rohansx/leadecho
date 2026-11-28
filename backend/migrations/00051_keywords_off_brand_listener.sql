-- +goose Up
-- The keyword judge, the weekly top-up and the add-keyword form put new
-- keywords on "the first active listener", which after onboarding is the
-- brand-mention one (created last, listed newest first). Its Skips drop posts
-- that never name the product, so buyer phrases there were scored down.
-- Move every keyword that does not name the product to the workspace's best
-- other active listener (find_buyers, then competitor_switchers, then
-- content_ideas, then any other); keep it where it is when there is none.
WITH moves AS (
    SELECT k.id AS keyword_id, best.id AS profile_id
    FROM keywords k
    JOIN monitoring_profiles cur ON cur.id = k.profile_id AND cur.goal = 'brand_mentions'
    CROSS JOIN LATERAL (
        SELECT p.id FROM monitoring_profiles p
        WHERE p.workspace_id = k.workspace_id AND p.is_active AND p.goal <> 'brand_mentions'
        ORDER BY CASE p.goal WHEN 'find_buyers' THEN 0 WHEN 'competitor_switchers' THEN 1
                             WHEN 'content_ideas' THEN 2 ELSE 3 END, p.created_at
        LIMIT 1
    ) best
    WHERE NOT EXISTS (
        SELECT 1 FROM brand_profiles b
        WHERE b.workspace_id = k.workspace_id AND b.product <> ''
          AND position(lower(b.product) IN lower(k.term)) > 0
    )
)
UPDATE keywords k SET profile_id = m.profile_id
FROM moves m WHERE k.id = m.keyword_id;

-- +goose Down
-- Not reversible: which keywords were wrongly on the brand listener is not
-- recorded. Moving them back would reintroduce the bug.
SELECT 1;
