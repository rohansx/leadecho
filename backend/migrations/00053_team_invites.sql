-- +goose Up
-- Team invites: an admin invites an email into their workspace with a role.
-- Only the token's sha256 is stored. One pending invite per (workspace, email);
-- inviting again replaces it.
CREATE TABLE workspace_invites (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email        TEXT NOT NULL,
    role         user_role NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    invited_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    accepted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX idx_workspace_invites_pending
    ON workspace_invites(workspace_id, email) WHERE accepted_at IS NULL;
CREATE INDEX idx_workspace_invites_email ON workspace_invites(email) WHERE accepted_at IS NULL;

-- Removing a member must not be blocked by rows they authored.
ALTER TABLE replies DROP CONSTRAINT IF EXISTS replies_posted_by_fkey,
    ADD CONSTRAINT replies_posted_by_fkey FOREIGN KEY (posted_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE replies DROP CONSTRAINT IF EXISTS replies_approved_by_fkey,
    ADD CONSTRAINT replies_approved_by_fkey FOREIGN KEY (approved_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE lead_events DROP CONSTRAINT IF EXISTS lead_events_changed_by_fkey,
    ADD CONSTRAINT lead_events_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE workflows DROP CONSTRAINT IF EXISTS workflows_created_by_fkey,
    ADD CONSTRAINT workflows_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE workflows DROP CONSTRAINT IF EXISTS workflows_created_by_fkey,
    ADD CONSTRAINT workflows_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id);
ALTER TABLE lead_events DROP CONSTRAINT IF EXISTS lead_events_changed_by_fkey,
    ADD CONSTRAINT lead_events_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES users(id);
ALTER TABLE replies DROP CONSTRAINT IF EXISTS replies_approved_by_fkey,
    ADD CONSTRAINT replies_approved_by_fkey FOREIGN KEY (approved_by) REFERENCES users(id);
ALTER TABLE replies DROP CONSTRAINT IF EXISTS replies_posted_by_fkey,
    ADD CONSTRAINT replies_posted_by_fkey FOREIGN KEY (posted_by) REFERENCES users(id);
DROP TABLE IF EXISTS workspace_invites;
