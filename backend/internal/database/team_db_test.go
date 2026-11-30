package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB-backed: invites count as seats, re-inviting replaces, an invite makes
// exactly one verified member with its role, the last admin can't be demoted
// or removed, and removing a member keeps the replies they posted.
func TestTeamInvitesDB(t *testing.T) {
	dsn := os.Getenv("LEADECHO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("LEADECHO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q := New(pool)

	var ws, admin string
	if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('tm-'||gen_random_uuid(), 'Team WS', 'tm-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws) })
	if err := pool.QueryRow(ctx, `INSERT INTO users (clerk_user_id, workspace_id, email, name, role) VALUES ('tm-'||gen_random_uuid(), $1, 'owner-'||gen_random_uuid()||'@t.test', 'Owner', 'admin') RETURNING id`, ws).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	suffix := time.Now().Format("150405.000000")
	ed, vw := "ed-"+suffix+"@t.test", "vw-"+suffix+"@t.test"
	exp := time.Now().Add(time.Hour)

	if _, err := q.UpsertInvite(ctx, ws, ed, UserRoleViewer, "h1-"+suffix, admin, exp); err != nil {
		t.Fatal(err)
	}
	// Re-inviting replaces the pending invite (new token and role), no second row.
	if _, err := q.UpsertInvite(ctx, ws, ed, UserRoleEditor, "h2-"+suffix, admin, exp); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertInvite(ctx, ws, vw, UserRoleViewer, "h3-"+suffix, admin, exp); err != nil {
		t.Fatal(err)
	}
	if n, _ := q.SeatsUsed(ctx, ws, ""); n != 3 {
		t.Fatalf("seats used = %d, want 3 (owner + 2 invites)", n)
	}
	if n, _ := q.SeatsUsed(ctx, ws, ed); n != 2 {
		t.Fatalf("seats used except re-invited = %d, want 2", n)
	}
	if ok, _ := q.HasLiveInvite(ctx, ed); !ok {
		t.Fatal("live invite not found")
	}
	if info, err := q.GetLiveInvite(ctx, "h2-"+suffix); err != nil || info.Email != ed || info.WorkspaceName != "Team WS" || info.InvitedBy != "Owner" {
		t.Fatalf("invite info = %+v, %v", info, err)
	}
	if _, err := q.GetLiveInvite(ctx, "h1-"+suffix); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("replaced token still works: %v", err)
	}

	// Token join: one verified editor; the token can't be used again.
	u, err := q.JoinByInviteToken(ctx, "h2-"+suffix, JoinParams{Name: "Ed", PasswordHash: "x"})
	if err != nil || u.WorkspaceID != ws || u.Role != UserRoleEditor || !u.EmailVerified || u.Email != ed || u.ClerkUserID != "email_"+ed {
		t.Fatalf("join = %+v, %v", u, err)
	}
	if _, err := q.JoinByInviteToken(ctx, "h2-"+suffix, JoinParams{Name: "Ed"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("second join: %v", err)
	}
	// Email join (provider-verified address).
	v, err := q.JoinByInviteEmail(ctx, vw, JoinParams{ExternalID: "google_" + suffix, Name: "Vi"})
	if err != nil || v.Role != UserRoleViewer || v.ClerkUserID != "google_"+suffix || v.PasswordHash.Valid {
		t.Fatalf("email join = %+v, %v", v, err)
	}
	// An invite for an email that already has an account: no member, invite unused.
	if _, err := q.UpsertInvite(ctx, ws, ed, UserRoleViewer, "h4-"+suffix, admin, exp); err != nil {
		t.Fatal(err)
	}
	if _, err := q.JoinByInviteToken(ctx, "h4-"+suffix, JoinParams{Name: "Dup"}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email join: %v", err)
	}
	if _, err := q.GetLiveInvite(ctx, "h4-"+suffix); err != nil {
		t.Fatalf("failed join used up the invite: %v", err)
	}
	if ok, _ := q.RevokeInvite(ctx, ws, mustInviteID(t, pool, "h4-"+suffix)); !ok {
		t.Fatal("revoke failed")
	}

	// Last admin can't be demoted or removed; a second admin unlocks it.
	if err := q.SetMemberRole(ctx, ws, admin, UserRoleEditor); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote last admin: %v", err)
	}
	if err := q.RemoveMember(ctx, ws, admin); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("remove last admin: %v", err)
	}
	if err := q.SetMemberRole(ctx, ws, u.ID, UserRoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := q.SetMemberRole(ctx, ws, admin, UserRoleEditor); err != nil {
		t.Fatalf("demote with a second admin: %v", err)
	}
	var sv int32
	pool.QueryRow(ctx, `SELECT session_version FROM users WHERE id = $1`, admin).Scan(&sv)
	if sv != 1 {
		t.Fatalf("role change must revoke sessions, session_version = %d", sv)
	}
	if err := q.SetMemberRole(ctx, "00000000-0000-0000-0000-000000000009", admin, UserRoleAdmin); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("other workspace: %v", err)
	}

	// Removing a member keeps the reply they posted (posted_by goes NULL).
	var reply string
	err = pool.QueryRow(ctx, `
		WITH m AS (INSERT INTO mentions (workspace_id, platform, platform_id, url, content)
		           VALUES ($1, 'hackernews', 'tm-'||gen_random_uuid(), 'https://x.test', 'c') RETURNING id)
		INSERT INTO replies (mention_id, workspace_id, content, posted_by)
		SELECT m.id, $1, 'r', $2 FROM m RETURNING id`, ws, v.ID).Scan(&reply)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.RemoveMember(ctx, ws, v.ID); err != nil {
		t.Fatal(err)
	}
	var postedBy *string
	if err := pool.QueryRow(ctx, `SELECT posted_by FROM replies WHERE id = $1`, reply).Scan(&postedBy); err != nil || postedBy != nil {
		t.Fatalf("reply after removal: posted_by=%v err=%v", postedBy, err)
	}
	if m, _ := q.ListTeamMembers(ctx, ws); len(m) != 2 {
		t.Fatalf("members = %d, want 2", len(m))
	}
}

func mustInviteID(t *testing.T, pool *pgxpool.Pool, hash string) string {
	var id string
	if err := pool.QueryRow(context.Background(), `SELECT id FROM workspace_invites WHERE token_hash = $1`, hash).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
