-- +goose Up
-- Every change to a workspace's paid data lands in ops_audit, whoever made
-- it: the /ops switch, the billing webhook, or SQL run by hand. Turning it off
-- locks Reddit, X and LinkedIn for that workspace, and a change with no
-- record once left one without leads for six days.
-- +goose StatementBegin
CREATE FUNCTION audit_paid_data() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO ops_audit (actor_email, action, workspace_id, detail)
    VALUES ('db:' || current_user, 'paid_data_changed', NEW.id,
            jsonb_build_object('from', OLD.paid_data, 'to', NEW.paid_data,
                               'plan', NEW.plan, 'application', current_setting('application_name', true)));
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_audit_paid_data
AFTER UPDATE OF paid_data ON workspaces
FOR EACH ROW WHEN (OLD.paid_data IS DISTINCT FROM NEW.paid_data)
EXECUTE FUNCTION audit_paid_data();

-- +goose Down
DROP TRIGGER workspaces_audit_paid_data ON workspaces;
DROP FUNCTION audit_paid_data();
