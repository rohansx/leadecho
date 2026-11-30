package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"leadecho/internal/database"
)

// DB-backed: an invited email that signs up through a provider joins the
// inviting workspace (no new workspace, no trial hook); a password sign-up
// for an invited email is turned away; the invite link creates the member
// and signs them in.
func TestInviteSignupDB(t *testing.T) {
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
	q := database.New(pool)
	h := NewEmailHandler(Config{JWTSecret: "s", FrontendURL: "http://app.test"}, q, nil, NewSessionVersions(q), zerolog.Nop())
	hooked := 0
	h.OnSignup = func(context.Context, string) error { hooked++; return nil }

	var ws string
	if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('iv-'||gen_random_uuid(), 'Acme', 'iv-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws) })
	sfx := time.Now().Format("150405.000000")
	g, p := "g-"+sfx+"@t.test", "p-"+sfx+"@t.test"
	exp := time.Now().Add(time.Hour)

	// Provider-verified sign-up with a live invite joins Acme.
	if _, err := q.UpsertInvite(ctx, ws, g, database.UserRoleEditor, "hg-"+sfx, "", exp); err != nil {
		t.Fatal(err)
	}
	u, gotWS, err := h.createAccount(ctx, "google_"+sfx, g, "Gee", "", "", true)
	if err != nil || u.WorkspaceID != ws || gotWS.ID != ws || u.Role != database.UserRoleEditor || hooked != 0 {
		t.Fatalf("join on signup: user=%+v ws=%s err=%v hooked=%d", u, gotWS.ID, err, hooked)
	}

	// Password sign-up for an invited email: refused, pointing at the invite.
	raw, hash, _ := NewInviteToken()
	if _, err := q.UpsertInvite(ctx, ws, p, database.UserRoleViewer, hash, "", exp); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{"email":"`+p+`","password":"longenough1","name":"Pea"}`))
	req.Header.Set("Content-Type", "application/json")
	h.Register(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "invite_pending") {
		t.Fatalf("register invited email: %d %s", rec.Code, rec.Body)
	}

	// The invite link: info, then accept with a password -> signed in as a viewer.
	rec = httptest.NewRecorder()
	h.InviteInfo(rec, httptest.NewRequest(http.MethodGet, "/auth/invite?token="+raw, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"workspace_name":"Acme"`) {
		t.Fatalf("invite info: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/auth/invite/accept", strings.NewReader(`{"token":"`+raw+`","name":"Pea","password":"longenough1"}`))
	req.Header.Set("Content-Type", "application/json")
	h.AcceptInvite(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Header().Get("Set-Cookie"), "session=") {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	m, err := q.FindUserByEmail(ctx, p)
	if err != nil || m.WorkspaceID != ws || m.Role != database.UserRoleViewer || !m.EmailVerified {
		t.Fatalf("accepted member = %+v, %v", m, err)
	}
	// The link works once.
	rec = httptest.NewRecorder()
	h.InviteInfo(rec, httptest.NewRequest(http.MethodGet, "/auth/invite?token="+raw, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("used invite still shows: %d", rec.Code)
	}
}
