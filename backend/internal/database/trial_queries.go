package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Hand-written free-trial queries (billing/trial.go). See migration 00052.

// StartTrial puts a brand-new Free workspace on `plan` until `ends`, with paid
// data, and sets its balance to `credits` (recorded in the ledger once).
// Only a workspace that is on Free and has never had a plan or a trial
// qualifies, so it can't be repeated. Returns false when nothing changed.
func (q *Queries) StartTrial(ctx context.Context, workspaceID, plan string, keywordLimit, credits int32, ends time.Time) (bool, error) {
	var id string
	err := q.db.QueryRow(ctx, `
WITH cur AS (
    SELECT id, credit_balance FROM workspaces
    WHERE id = $1 AND plan = 'free' AND plan_source = 'free' AND plan_renews_at IS NULL
      AND dodo_subscription_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM credit_ledger l WHERE l.workspace_id = $1 AND l.ref = 'trial:' || $1::text)
    FOR UPDATE
), w AS (
    UPDATE workspaces ws
    SET plan = $2, plan_source = 'trial', paid_data = true, keyword_limit = $3,
        plan_renews_at = $5, credit_balance = GREATEST(cur.credit_balance, $4::int), updated_at = now()
    FROM cur WHERE ws.id = cur.id
    RETURNING ws.id, cur.credit_balance AS before, ws.credit_balance AS after
), l AS (
    INSERT INTO credit_ledger (workspace_id, delta, balance_after, reason, ref)
    SELECT id, after - before, after, 'trial', 'trial:' || id::text FROM w
    ON CONFLICT (workspace_id, ref) DO NOTHING
)
SELECT id::text FROM w`, workspaceID, plan, keywordLimit, credits, ends).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ExpiredTrial is a workspace whose trial just ended.
type ExpiredTrial struct {
	WorkspaceID         string
	KeywordsDeactivated int64
}

// ExpireTrials moves every trial past its end back to Free in one statement:
// no paid data, Free's keyword limit (keeping the keywords that found the
// most leads), and at most Free's credit allowance plus any top-ups they
// bought (the cut is in the ledger). A workspace that bought a plan meanwhile
// is no longer plan_source 'trial'.
// ponytail: a subscription webhook landing after expiry restores the plan and
// its credits but not the trial's leftover credits or its exact keywords.
func (q *Queries) ExpireTrials(ctx context.Context, keywordLimit, credits int32) ([]ExpiredTrial, error) {
	rows, err := q.db.Query(ctx, `
WITH due AS (
    SELECT id, credit_balance FROM workspaces
    WHERE plan_source = 'trial' AND plan_renews_at <= now()
    FOR UPDATE
), upd AS (
    UPDATE workspaces w
    SET plan = 'free', plan_source = 'free', paid_data = false, keyword_limit = $1,
        plan_renews_at = NULL,
        credit_balance = LEAST(w.credit_balance, $2::int + COALESCE((SELECT sum(delta) FROM credit_ledger l
                                                                     WHERE l.workspace_id = w.id AND l.reason = 'topup'), 0)::int),
        credits_refreshed_at = now(), updated_at = now()
    FROM due WHERE w.id = due.id
    RETURNING w.id, due.credit_balance AS before, w.credit_balance AS after
), led AS (
    INSERT INTO credit_ledger (workspace_id, delta, balance_after, reason, ref)
    SELECT id, after - before, after, 'trial_ended', 'trial-end:' || id::text FROM upd WHERE after < before
    ON CONFLICT (workspace_id, ref) DO NOTHING
), ranked AS (
    SELECT k.id, k.workspace_id, row_number() OVER (
        PARTITION BY k.workspace_id
        ORDER BY (SELECT count(*) FROM mentions m JOIN leads ld ON ld.mention_id = m.id WHERE m.keyword_id = k.id) DESC,
                 k.created_at, k.id) AS rn
    FROM keywords k JOIN upd ON upd.id = k.workspace_id
    WHERE k.is_active
), off AS (
    UPDATE keywords k SET is_active = false, updated_at = now()
    FROM ranked r WHERE k.id = r.id AND r.rn > $1::int
    RETURNING k.workspace_id
)
SELECT upd.id::text, (SELECT count(*) FROM off WHERE off.workspace_id = upd.id)
FROM upd`, keywordLimit, credits)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExpiredTrial
	for rows.Next() {
		var e ExpiredTrial
		if err := rows.Scan(&e.WorkspaceID, &e.KeywordsDeactivated); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
