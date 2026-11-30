-- +goose Up
-- Free trial: new hosted sign-ups get Pro for a week with no card
-- (billing/trial.go). plan_source 'trial' marks it; plan_renews_at holds when it ends.
ALTER TABLE workspaces DROP CONSTRAINT workspaces_plan_source_check;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_plan_source_check CHECK (plan_source IN ('free', 'dodo', 'comp', 'trial'));

-- +goose Down
UPDATE workspaces SET plan = 'free', plan_source = 'free', paid_data = false, keyword_limit = 3, plan_renews_at = NULL
WHERE plan_source = 'trial';
ALTER TABLE workspaces DROP CONSTRAINT workspaces_plan_source_check;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_plan_source_check CHECK (plan_source IN ('free', 'dodo', 'comp'));
