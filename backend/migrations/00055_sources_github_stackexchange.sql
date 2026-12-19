-- +goose Up
-- sources: GitHub issues and Stack Exchange questions (free public search
-- APIs). Opt-in per keyword; not added to any default platform list.
-- Not used elsewhere in this migration, so they are safe inside the transaction.
ALTER TYPE platform_type ADD VALUE IF NOT EXISTS 'github';
ALTER TYPE platform_type ADD VALUE IF NOT EXISTS 'stackexchange';

-- +goose Down
-- Postgres cannot drop an enum value; 'github' and 'stackexchange' stay.
