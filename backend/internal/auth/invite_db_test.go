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

// DB-backed: a provider sign-up joins the inviting workspace only when it came
// through the invite link with the invited email; without the link it gets
// its own workspace; a password sign-up for an invited email still works; the
// invite link creates the member and signs them in.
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

	// Provider-verified sign-up for an invited email WITHOUT the invite link:
	// their own workspace (an admin can't pull strangers in).
	sq := "sq-"+sfx+"@t.test"
	if err := q.CreateInvite(ctx, ws, sq, database.UserRoleEditor, "hsq-"+sfx, "", exp, 0); err != nil {
		t.Fatal(err)
	}
	own, ownWS, err := h.createAccount(ctx, "google_sq"+sfx, sq, "Sq", "", "", true)
	if err != nil || own.WorkspaceID == ws || ownWS.ID == ws || hooked != 1 {
		t.Fatalf("no-link signup joined: user=%+v err=%v hooked=%d", own, err, hooked)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ownWS.ID) })

	// With the invite link (token in ctx) and the matching verified email: joins Acme.
	graw, ghash, _ := NewInviteToken()
	if err := q.CreateInvite(ctx, ws, g, database.UserRoleEditor, ghash, "", exp, 0); err != nil {
		t.Fatal(err)
	}
	carrier := &inviteCarrier{token: graw}
	u, gotWS, err := h.createAccount(withInvite(ctx, carrier), "google_"+sfx, g, "Gee", "", "", true)
	if err != nil || u.WorkspaceID != ws || gotWS.ID != ws || u.Role != database.UserRoleEditor || !carrier.joined || hooked != 1 {
		t.Fatalf("join on signup: user=%+v ws=%s err=%v joined=%v hooked=%d", u, gotWS.ID, err, carrier.joined, hooked)
	}

	// StartInvite keeps the token in a cookie and hands off to the provider.
	rec := httptest.NewRecorder()
	h.StartInvite(rec, httptest.NewRequest(http.MethodGet, "/auth/invite/start?token=abc&via=oidc", nil))
	if loc := rec.Header().Get("Location"); loc != "http://app.test/api/v1/auth/oidc?screen=register" || !strings.Contains(rec.Header().Get("Set-Cookie"), "le_invite=abc") {
		t.Fatalf("start invite: %s %v", loc, rec.Header())
	}
	rec = httptest.NewRecorder()
	h.StartInvite(rec, httptest.NewRequest(http.MethodGet, "/auth/invite/start?token=abc&via=evil.example", nil))
	if rec.Header().Get("Location") != "http://app.test/login" || rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("bad provider accepted: %v", rec.Header())
	}

	// Password sign-up for an invited email is not blocked (the invite just stays unused).
	sq2 := "sq2-"+sfx+"@t.test"
	if err := q.CreateInvite(ctx, ws, sq2, database.UserRoleViewer, "hsq2-"+sfx, "", exp, 0); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{"email":"`+sq2+`","password":"longenough1","name":"Sq2"}`))
	req.Header.Set("Content-Type", "application/json")
	h.Register(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register invited email: %d %s", rec.Code, rec.Body)
	}
	if reg, err := q.FindUserByEmail(ctx, sq2); err == nil {
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, reg.WorkspaceID) })
	}

	raw, hash, _ := NewInviteToken()
	if err := q.CreateInvite(ctx, ws, p, database.UserRoleViewer, hash, "", exp, 0); err != nil {
		t.Fatal(err)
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
