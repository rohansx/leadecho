-- +goose NO TRANSACTION

-- +goose Up
-- Market talk (GET /market, and the filter's known-stories lookup) reads a
-- workspace's recent posts that carry platform_metadata.market: a small
-- partial index instead of scanning every recent post. CONCURRENTLY keeps
-- mentions writable while it builds; the DROP first makes a retry rebuild an
-- INVALID index left by a failed build.
DROP INDEX CONCURRENTLY IF EXISTS idx_mentions_market;
CREATE INDEX CONCURRENTLY idx_mentions_market ON mentions (workspace_id, created_at DESC)
    WHERE platform_metadata ? 'market';

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS idx_mentions_market;
