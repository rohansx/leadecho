package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"leadecho/internal/database"
	"leadecho/internal/kcadmin"
)

type fakeLogins struct {
	err              error
	created, deleted []string
	verified         bool
}

func (f *fakeLogins) CreateUser(_ context.Context, email, _, _ string, verified bool) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.created, f.verified = append(f.created, email), verified
	return "kc-" + email, nil
}

func (f *fakeLogins) DeleteUserRetry(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

// DB-backed: with Keycloak, accepting an invite with a password creates a
// verified Keycloak login (no LeadEcho password) and signs in; an existing
// login still joins; a Keycloak failure leaves the invite usable.
func TestAcceptInviteKeycloakDB(t *testing.T) {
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
	kc := &fakeLogins{}
	h.SetInviteLogins(kc)

	var ws string
	if err := pool.QueryRow(ctx, `INSERT INTO workspaces (clerk_org_id, name, slug) VALUES ('kc-'||gen_random_uuid(), 'Acme', 'kc-'||gen_random_uuid()) RETURNING id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws) })
	sfx := time.Now().Format("150405.000000")
	exp := time.Now().Add(time.Hour)
	newInvite := func(email string) string {
		raw, hash, _ := NewInviteToken()
		if err := q.CreateInvite(ctx, ws, email, database.UserRoleEditor, hash, "", exp, 0); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	accept := func(token string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/auth/invite/accept", strings.NewReader(`{"token":"`+token+`","name":"Kay Cee","password":"longenough1"}`))
		req.Header.Set("Content-Type", "application/json")
		h.AcceptInvite(rec, req)
		return rec
	}

	// Keycloak down: 502, nothing joined, the invite still works.
	a := "a-" + sfx + "@t.test"
	tokA := newInvite(a)
	kc.err = errors.New("keycloak unreachable")
	if rec := accept(tokA); rec.Code != http.StatusBadGateway {
		t.Fatalf("keycloak down: %d %s", rec.Code, rec.Body)
	}
	if _, err := q.GetLiveInvite(ctx, hashToken(tokA)); err != nil {
		t.Fatalf("invite used up by a failed accept: %v", err)
	}

	// Keycloak up: verified login created, member joined without a LeadEcho password, signed in.
	kc.err = nil
	rec := accept(tokA)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Header().Get("Set-Cookie"), "session=") || !strings.Contains(rec.Body.String(), `"had_login":false`) {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	if len(kc.created) != 1 || kc.created[0] != a || !kc.verified {
		t.Fatalf("keycloak user: created=%v verified=%v", kc.created, kc.verified)
	}
	m, err := q.FindUserByEmail(ctx, a)
	if err != nil || m.WorkspaceID != ws || m.PasswordHash.Valid || !m.EmailVerified || m.Role != database.UserRoleEditor {
		t.Fatalf("member = %+v, %v", m, err)
	}

	// They already had a Keycloak login with that email: still joins.
	b := "b-" + sfx + "@t.test"
	tokB := newInvite(b)
	kc.err = kcadmin.ErrUserExists
	if rec := accept(tokB); rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"had_login":true`) {
		t.Fatalf("existing login: %d %s", rec.Code, rec.Body)
	}
	if len(kc.deleted) != 0 {
		t.Fatalf("deleted keycloak users: %v", kc.deleted)
	}

	// StartInvite passes an IdP hint through to the OIDC sign-in.
	rec = httptest.NewRecorder()
	h.StartInvite(rec, httptest.NewRequest(http.MethodGet, "/auth/invite/start?token=abc&via=oidc&idp=google", nil))
	if loc := rec.Header().Get("Location"); loc != "http://app.test/api/v1/auth/oidc?idp=google" {
		t.Fatalf("start with idp: %s", loc)
	}
}
