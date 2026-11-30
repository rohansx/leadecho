package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"leadecho/internal/database"
)

// Team invites. An admin invites an email (handler/team.go); the invitee gets
// a link to /invite?token=..., which shows the invite (GET /auth/invite) and
// either sets a password (POST /auth/invite/accept: the emailed token proves
// the address) or signs in with Google/SSO through GET /auth/invite/start,
// which keeps the token in a short-lived cookie so the OAuth callback can
// join a provider-verified email that matches the invite. Nobody joins a
// workspace without the link.

// InviteTTL is how long an invite link works.
const InviteTTL = 7 * 24 * time.Hour

// NewInviteToken returns the raw token for the link and the hash to store.
func NewInviteToken() (raw, hash string, err error) { return newToken() }

// InviteLink is the page the invite email points to.
func (h *EmailHandler) InviteLink(raw string) string {
	return h.frontendURL + "/invite?token=" + url.QueryEscape(raw)
}

// MailInvite emails the invite. sent is false when email is off (self-host
// without Resend): the admin then shares the link by hand.
func (h *EmailHandler) MailInvite(ctx context.Context, to, inviter, workspace, raw string) (sent bool, err error) {
	if !h.mail.enabled() {
		return false, nil
	}
	return true, h.mail.invite(ctx, to, inviter, workspace, h.InviteLink(raw))
}

// ForgetSession drops a user's cached session version (after a role change
// or removal) so their next request re-reads it.
func (h *EmailHandler) ForgetSession(userID string) { h.versions.Forget(userID) }

// InviteInfo shows a live invite to the invite page.
func (h *EmailHandler) InviteInfo(w http.ResponseWriter, r *http.Request) {
	if h.limited(w, r, "invite:ip:"+h.ip(r), ipRule) {
		return
	}
	token := r.URL.Query().Get("token")
	if token == "" || len(token) > 256 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this invite is invalid or has expired"})
		return
	}
	info, err := h.queries.GetLiveInvite(r.Context(), hashToken(token))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this invite is invalid or has expired"})
	case err != nil:
		h.fail(w, err, "load invite")
	default:
		writeJSON(w, http.StatusOK, info)
	}
}

// AcceptInvite creates the invited member with a password and signs them in.
func (h *EmailHandler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	if h.limited(w, r, "invite:ip:"+h.ip(r), ipRule) {
		return
	}
	var body struct{ Token, Name, Password string }
	if !decode(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Token == "" || body.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}
	if err := validatePassword(body.Password); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		h.fail(w, err, "hash password")
		return
	}
	user, err := h.queries.JoinByInviteToken(r.Context(), hashToken(body.Token), "", database.JoinParams{
		Name: body.Name, PasswordHash: string(hash)})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this invite is invalid or has expired"})
		return
	case errors.Is(err, database.ErrEmailTaken):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this email already has a LeadEcho account: sign in instead"})
		return
	case err != nil:
		h.fail(w, err, "accept invite")
		return
	}
	h.logger.Info().Str("user_id", user.ID).Str("workspace_id", user.WorkspaceID).Msg("invited user joined")
	if !h.startSession(w, user, user.WorkspaceID, user.SessionVersion) {
		return
	}
	writeJSON(w, http.StatusCreated, userJSON(user, user.WorkspaceID))
}

const (
	inviteCookie    = "le_invite"
	inviteCookieTTL = 30 * time.Minute
)

// inviteProviders are the sign-in routes /auth/invite/start may hand off to.
var inviteProviders = map[string]bool{"oidc": true, "google": true, "github": true}

// StartInvite keeps the invite token in a cookie for the OAuth callback and
// sends the invitee to the provider (?via=oidc|google|github).
func (h *EmailHandler) StartInvite(w http.ResponseWriter, r *http.Request) {
	token, via := r.URL.Query().Get("token"), r.URL.Query().Get("via")
	if token == "" || len(token) > 256 || !inviteProviders[via] {
		http.Redirect(w, r, h.frontendURL+"/login", http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: inviteCookie, Value: token, Path: "/api/v1/auth", MaxAge: int(inviteCookieTTL.Seconds()),
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
	next := "/api/v1/auth/" + via
	if via == "oidc" {
		next += "?screen=register"
	}
	http.Redirect(w, r, h.frontendURL+next, http.StatusFound)
}

// inviteCarrier passes the invite token from the OAuth callback to
// createAccount, and back whether it was used.
type inviteCarrier struct {
	token  string
	joined bool
}

type inviteKey struct{}

func withInvite(ctx context.Context, c *inviteCarrier) context.Context {
	return context.WithValue(ctx, inviteKey{}, c)
}

func inviteFrom(ctx context.Context) *inviteCarrier {
	c, _ := ctx.Value(inviteKey{}).(*inviteCarrier)
	return c
}

// takeInviteCookie reads and clears the invite cookie; nil when absent.
func (h *EmailHandler) takeInviteCookie(w http.ResponseWriter, r *http.Request) *inviteCarrier {
	c, err := r.Cookie(inviteCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: inviteCookie, Value: "", Path: "/api/v1/auth", MaxAge: -1, HttpOnly: true, Secure: h.secure})
	return &inviteCarrier{token: c.Value}
}
