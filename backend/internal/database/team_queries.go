package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Hand-written team queries (sqlc is not used). See migration 00053.

const userCols = `id, clerk_user_id, workspace_id, email, name, avatar_url, role, is_active,
	last_active_at, created_at, updated_at, password_hash, email_verified, session_version`

func scanUser(row pgx.Row) (User, error) {
	var i User
	err := row.Scan(&i.ID, &i.ClerkUserID, &i.WorkspaceID, &i.Email, &i.Name, &i.AvatarUrl, &i.Role,
		&i.IsActive, &i.LastActiveAt, &i.CreatedAt, &i.UpdatedAt, &i.PasswordHash,
		&i.EmailVerified, &i.SessionVersion)
	return i, err
}

type TeamMember struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      UserRole  `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func (q *Queries) ListTeamMembers(ctx context.Context, workspaceID string) ([]TeamMember, error) {
	rows, err := q.db.Query(ctx,
		`SELECT id, name, email, role, created_at FROM users WHERE workspace_id = $1 ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TeamMember, error) {
		var m TeamMember
		return m, r.Scan(&m.ID, &m.Name, &m.Email, &m.Role, &m.CreatedAt)
	})
}

type PendingInvite struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      UserRole  `json:"role"`
	InvitedBy string    `json:"invited_by"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ListPendingInvites: not accepted and not expired.
func (q *Queries) ListPendingInvites(ctx context.Context, workspaceID string) ([]PendingInvite, error) {
	rows, err := q.db.Query(ctx, `
		SELECT i.id, i.email, i.role, COALESCE(u.name, ''), i.created_at, i.expires_at
		FROM workspace_invites i LEFT JOIN users u ON u.id = i.invited_by
		WHERE i.workspace_id = $1 AND i.accepted_at IS NULL AND i.expires_at > now()
		ORDER BY i.created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PendingInvite, error) {
		var p PendingInvite
		return p, r.Scan(&p.ID, &p.Email, &p.Role, &p.InvitedBy, &p.CreatedAt, &p.ExpiresAt)
	})
}

// SeatsUsed counts members plus live invites, excluding a live invite for
// exceptEmail (re-inviting someone replaces their invite, so it isn't a new seat).
func (q *Queries) SeatsUsed(ctx context.Context, workspaceID, exceptEmail string) (int, error) {
	var n int
	err := q.db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM users WHERE workspace_id = $1)
		     + (SELECT count(*) FROM workspace_invites
		        WHERE workspace_id = $1 AND accepted_at IS NULL AND expires_at > now() AND email <> $2)`,
		workspaceID, exceptEmail).Scan(&n)
	return n, err
}

// Invite rate limits: invites (new or re-sent) per workspace per day, and the
// wait before the same email can be re-sent.
const (
	InvitesPerDay      = 20
	InviteResendWindow = 10 * time.Minute
)

var (
	ErrSeatLimit       = errors.New("seat limit reached")
	ErrInviteRateLimit = errors.New("too many invites")
)

// CreateInvite creates the workspace's pending invite for email, or replaces
// an existing one (new token, role and expiry). It holds the workspace row
// lock so concurrent invites can't pass the seat check together. seatLimit
// 0 = unlimited. ErrSeatLimit / ErrInviteRateLimit when refused.
func (q *Queries) CreateInvite(ctx context.Context, workspaceID, email string, role UserRole, tokenHash, invitedBy string, expires time.Time, seatLimit int) error {
	return q.withWorkspaceLock(ctx, workspaceID, func(tx *Queries) error {
		var sentToday int
		var recent bool
		if err := tx.db.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE created_at > now() - interval '1 day'),
			       COALESCE(bool_or(email = $2 AND created_at > now() - make_interval(secs => $3)), false)
			FROM workspace_invites WHERE workspace_id = $1`,
			workspaceID, email, InviteResendWindow.Seconds()).Scan(&sentToday, &recent); err != nil {
			return err
		}
		if recent || sentToday >= InvitesPerDay {
			return ErrInviteRateLimit
		}
		if seatLimit > 0 {
			used, err := tx.SeatsUsed(ctx, workspaceID, email)
			if err != nil {
				return err
			}
			if used >= seatLimit {
				return ErrSeatLimit
			}
		}
		_, err := tx.db.Exec(ctx, `
			INSERT INTO workspace_invites (workspace_id, email, role, token_hash, invited_by, expires_at)
			VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6)
			ON CONFLICT (workspace_id, email) WHERE accepted_at IS NULL
			DO UPDATE SET role = EXCLUDED.role, token_hash = EXCLUDED.token_hash,
			              invited_by = EXCLUDED.invited_by, created_at = now(), expires_at = EXCLUDED.expires_at`,
			workspaceID, email, role, tokenHash, invitedBy, expires)
		return err
	})
}

// RevokeInvite cancels a pending invite. The row is kept (expired) so the
// rate limits still see it.
func (q *Queries) RevokeInvite(ctx context.Context, workspaceID, id string) (bool, error) {
	tag, err := q.db.Exec(ctx, `UPDATE workspace_invites SET expires_at = now()
		WHERE id = $1 AND workspace_id = $2 AND accepted_at IS NULL AND expires_at > now()`, id, workspaceID)
	return tag.RowsAffected() == 1, err
}

// withWorkspaceLock runs fn in a transaction holding the workspace row lock,
// so checks that count rows (seats, admins) and the write after them can't
// interleave with another request for the same workspace.
func (q *Queries) withWorkspaceLock(ctx context.Context, workspaceID string, fn func(tx *Queries) error) error {
	b, ok := q.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return errors.New("database handle can't begin a transaction")
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `SELECT id FROM workspaces WHERE id = $1 FOR UPDATE`, workspaceID).Scan(&id); err != nil {
		return err
	}
	if err := fn(q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type InviteInfo struct {
	Email         string   `json:"email"`
	Role          UserRole `json:"role"`
	WorkspaceName string   `json:"workspace_name"`
	InvitedBy     string   `json:"invited_by"`
}

// GetLiveInvite looks up a pending, unexpired invite by token hash.
func (q *Queries) GetLiveInvite(ctx context.Context, tokenHash string) (InviteInfo, error) {
	var i InviteInfo
	err := q.db.QueryRow(ctx, `
		SELECT i.email, i.role, w.name, COALESCE(u.name, '')
		FROM workspace_invites i
		JOIN workspaces w ON w.id = i.workspace_id
		LEFT JOIN users u ON u.id = i.invited_by
		WHERE i.token_hash = $1 AND i.accepted_at IS NULL AND i.expires_at > now()`, tokenHash,
	).Scan(&i.Email, &i.Role, &i.WorkspaceName, &i.InvitedBy)
	return i, err
}

// JoinParams is the new member's account; the workspace, email and role come
// from the invite.
type JoinParams struct {
	ExternalID   string // clerk_user_id; "" = "email_" + the invite's email
	Name         string
	AvatarURL    string
	PasswordHash string
}

// JoinByInviteToken accepts the invite with this token hash and creates the
// member in one statement, so an invite is never used without an account (or
// twice). email, when set, must be the invite's (a provider-verified sign-in).
// Other live invites for the email are cancelled: the address now has an
// account. pgx.ErrNoRows: no matching live invite. ErrEmailTaken: the email
// already has an account.
func (q *Queries) JoinByInviteToken(ctx context.Context, tokenHash, email string, p JoinParams) (User, error) {
	u, err := scanUser(q.db.QueryRow(ctx, `
		WITH inv AS (
			UPDATE workspace_invites SET accepted_at = now()
			WHERE token_hash = $1 AND ($6 = '' OR email = $6)
			  AND accepted_at IS NULL AND expires_at > now()
			RETURNING id, workspace_id, email, role
		), others AS (
			UPDATE workspace_invites o SET expires_at = now()
			FROM inv WHERE o.email = inv.email AND o.id <> inv.id
			  AND o.accepted_at IS NULL AND o.expires_at > now()
		)
		INSERT INTO users (clerk_user_id, workspace_id, email, name, avatar_url, role, password_hash, email_verified)
		SELECT COALESCE(NULLIF($2, ''), 'email_' || inv.email), inv.workspace_id, inv.email, $3,
		       NULLIF($4, ''), inv.role, NULLIF($5, ''), true
		FROM inv
		RETURNING `+userCols,
		tokenHash, p.ExternalID, p.Name, p.AvatarURL, p.PasswordHash, email))
	if isEmailTaken(err) {
		return User{}, ErrEmailTaken
	}
	return u, err
}

// isEmailTaken: the insert hit the users email index, or the external-id one
// (derived from the email for password accounts, the provider identity
// otherwise): either way the person already has an account. Any other unique
// violation is a different error.
func isEmailTaken(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" &&
		(pg.ConstraintName == "idx_users_email" || pg.ConstraintName == "users_clerk_user_id_key")
}

// ErrLastAdmin: the change would leave the workspace without an admin.
var ErrLastAdmin = errors.New("a workspace needs at least one admin")

// SetMemberRole changes a member's role and revokes their sessions, so they
// sign in again with the new role. pgx.ErrNoRows: no such member.
func (q *Queries) SetMemberRole(ctx context.Context, workspaceID, userID string, role UserRole) error {
	return q.withWorkspaceLock(ctx, workspaceID, func(tx *Queries) error {
		var id string
		err := tx.db.QueryRow(ctx, `
			UPDATE users SET role = $3::user_role, session_version = session_version + 1, updated_at = now()
			WHERE id = $2 AND workspace_id = $1
			  AND ($3::user_role = 'admin' OR role <> 'admin'
			       OR (SELECT count(*) FROM users WHERE workspace_id = $1 AND role = 'admin') > 1)
			RETURNING id`, workspaceID, userID, role).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return tx.memberOrLastAdmin(ctx, workspaceID, userID)
		}
		return err
	})
}

// RemoveMember deletes a member's account. pgx.ErrNoRows: no such member.
func (q *Queries) RemoveMember(ctx context.Context, workspaceID, userID string) error {
	return q.withWorkspaceLock(ctx, workspaceID, func(tx *Queries) error {
		tag, err := tx.db.Exec(ctx, `
			DELETE FROM users WHERE id = $2 AND workspace_id = $1
			  AND (role <> 'admin' OR (SELECT count(*) FROM users WHERE workspace_id = $1 AND role = 'admin') > 1)`,
			workspaceID, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tx.memberOrLastAdmin(ctx, workspaceID, userID)
		}
		return nil
	})
}

// MemberRole is the user's current role in the workspace (read fresh, not
// from the session). pgx.ErrNoRows: not a member.
func (q *Queries) MemberRole(ctx context.Context, workspaceID, userID string) (UserRole, error) {
	var r UserRole
	err := q.db.QueryRow(ctx, `SELECT role FROM users WHERE id = $2 AND workspace_id = $1`, workspaceID, userID).Scan(&r)
	return r, err
}

// memberOrLastAdmin explains a no-op change: ErrLastAdmin if the member
// exists, else pgx.ErrNoRows.
func (q *Queries) memberOrLastAdmin(ctx context.Context, workspaceID, userID string) error {
	var ok bool
	if err := q.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $2 AND workspace_id = $1)`,
		workspaceID, userID).Scan(&ok); err != nil {
		return err
	}
	if ok {
		return ErrLastAdmin
	}
	return pgx.ErrNoRows
}
