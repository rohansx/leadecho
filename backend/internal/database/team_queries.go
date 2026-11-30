package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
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

// UpsertInvite creates the workspace's pending invite for email, or replaces
// an existing pending one (new token, role and expiry). Returns its id.
func (q *Queries) UpsertInvite(ctx context.Context, workspaceID, email string, role UserRole, tokenHash, invitedBy string, expires time.Time) (string, error) {
	var id string
	err := q.db.QueryRow(ctx, `
		INSERT INTO workspace_invites (workspace_id, email, role, token_hash, invited_by, expires_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6)
		ON CONFLICT (workspace_id, email) WHERE accepted_at IS NULL
		DO UPDATE SET role = EXCLUDED.role, token_hash = EXCLUDED.token_hash,
		              invited_by = EXCLUDED.invited_by, created_at = now(), expires_at = EXCLUDED.expires_at
		RETURNING id`,
		workspaceID, email, role, tokenHash, invitedBy, expires).Scan(&id)
	return id, err
}

func (q *Queries) RevokeInvite(ctx context.Context, workspaceID, id string) (bool, error) {
	tag, err := q.db.Exec(ctx,
		`DELETE FROM workspace_invites WHERE id = $1 AND workspace_id = $2 AND accepted_at IS NULL`, id, workspaceID)
	return tag.RowsAffected() == 1, err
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

// HasLiveInvite reports whether email has any pending, unexpired invite.
func (q *Queries) HasLiveInvite(ctx context.Context, email string) (bool, error) {
	var ok bool
	err := q.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_invites
		WHERE email = $1 AND accepted_at IS NULL AND expires_at > now())`, email).Scan(&ok)
	return ok, err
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
// twice). pgx.ErrNoRows: no live invite. ErrEmailTaken: the email already has
// an account.
func (q *Queries) JoinByInviteToken(ctx context.Context, tokenHash string, p JoinParams) (User, error) {
	return q.join(ctx, `token_hash = $1`, tokenHash, p)
}

// JoinByInviteEmail accepts the newest live invite for email (proven by the
// identity provider) and creates the member. Same errors as JoinByInviteToken.
func (q *Queries) JoinByInviteEmail(ctx context.Context, email string, p JoinParams) (User, error) {
	return q.join(ctx, `id = (SELECT id FROM workspace_invites WHERE email = $1
		AND accepted_at IS NULL AND expires_at > now() ORDER BY created_at DESC LIMIT 1)`, email, p)
}

func (q *Queries) join(ctx context.Context, match, arg string, p JoinParams) (User, error) {
	u, err := scanUser(q.db.QueryRow(ctx, `
		WITH inv AS (
			UPDATE workspace_invites SET accepted_at = now()
			WHERE `+match+` AND accepted_at IS NULL AND expires_at > now()
			RETURNING workspace_id, email, role
		)
		INSERT INTO users (clerk_user_id, workspace_id, email, name, avatar_url, role, password_hash, email_verified)
		SELECT COALESCE(NULLIF($2, ''), 'email_' || inv.email), inv.workspace_id, inv.email, $3,
		       NULLIF($4, ''), inv.role, NULLIF($5, ''), true
		FROM inv
		RETURNING `+userCols,
		arg, p.ExternalID, p.Name, p.AvatarURL, p.PasswordHash))
	if isUniqueViolation(err) {
		return User{}, ErrEmailTaken
	}
	return u, err
}

// ErrLastAdmin: the change would leave the workspace without an admin.
var ErrLastAdmin = errors.New("a workspace needs at least one admin")

// SetMemberRole changes a member's role and revokes their sessions, so they
// sign in again with the new role. pgx.ErrNoRows: no such member.
func (q *Queries) SetMemberRole(ctx context.Context, workspaceID, userID string, role UserRole) error {
	var id string
	err := q.db.QueryRow(ctx, `
		UPDATE users SET role = $3::user_role, session_version = session_version + 1, updated_at = now()
		WHERE id = $2 AND workspace_id = $1
		  AND ($3::user_role = 'admin' OR role <> 'admin'
		       OR (SELECT count(*) FROM users WHERE workspace_id = $1 AND role = 'admin') > 1)
		RETURNING id`, workspaceID, userID, role).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return q.memberOrLastAdmin(ctx, workspaceID, userID)
	}
	return err
}

// RemoveMember deletes a member's account. pgx.ErrNoRows: no such member.
func (q *Queries) RemoveMember(ctx context.Context, workspaceID, userID string) error {
	tag, err := q.db.Exec(ctx, `
		DELETE FROM users WHERE id = $2 AND workspace_id = $1
		  AND (role <> 'admin' OR (SELECT count(*) FROM users WHERE workspace_id = $1 AND role = 'admin') > 1)`,
		workspaceID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return q.memberOrLastAdmin(ctx, workspaceID, userID)
	}
	return nil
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
