package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"

	"leadecho/internal/api/middleware"
	"leadecho/internal/auth"
	"leadecho/internal/database"
)

// teamAuth is the slice of auth.EmailHandler the team endpoints use.
type teamAuth interface {
	InviteLink(raw string) string
	MailInvite(ctx context.Context, to, inviter, workspace, role, raw string) (bool, error)
	ForgetSession(userID string)
}

type seatLimiter interface {
	SeatLimit(ctx context.Context, wsID string) (int, string, error)
}

// TeamHandler: list members and invites (everyone), invite, change roles and
// remove people (admins).
type TeamHandler struct {
	q      *database.Queries
	auth   teamAuth
	seats  seatLimiter
	logger zerolog.Logger
}

func NewTeamHandler(q *database.Queries, a teamAuth, seats seatLimiter, logger zerolog.Logger) *TeamHandler {
	return &TeamHandler{q: q, auth: a, seats: seats, logger: logger}
}

var teamRoles = map[database.UserRole]bool{
	database.UserRoleAdmin: true, database.UserRoleEditor: true, database.UserRoleViewer: true,
}

func isAdmin(r *http.Request) bool {
	c := middleware.ClaimsFromContext(r.Context())
	return c != nil && c.Role == string(database.UserRoleAdmin)
}

// adminNow re-reads the caller's role, so a just-demoted admin's session
// can't change the team (sessions are only re-checked every few seconds),
// and writes 403 when they aren't an admin.
func (h *TeamHandler) adminNow(w http.ResponseWriter, r *http.Request, what string) bool {
	ctx := r.Context()
	if isAdmin(r) {
		role, err := h.q.MemberRole(ctx, middleware.WorkspaceID(ctx), middleware.UserID(ctx))
		if err == nil && role == database.UserRoleAdmin {
			return true
		}
	}
	writeError(w, http.StatusForbidden, "only workspace admins can "+what)
	return false
}

// jsonBody decodes a small JSON body. It insists on Content-Type
// application/json: a cross-origin form can't send that without a CORS
// preflight, so these cookie-authenticated writes can't be forged.
func jsonBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return false
	}
	return true
}

// idParam is the {id} path value when it's a UUID; otherwise it writes 404.
func idParam(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusNotFound, what+" not found")
		return "", false
	}
	return id, true
}

func (h *TeamHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ws := middleware.WorkspaceID(ctx)
	members, err := h.q.ListTeamMembers(ctx, ws)
	if err != nil {
		h.fail(w, err, "list members")
		return
	}
	invites := []database.PendingInvite{}
	if isAdmin(r) {
		if invites, err = h.q.ListPendingInvites(ctx, ws); err != nil {
			h.fail(w, err, "list invites")
			return
		}
	}
	limit, plan, err := h.seats.SeatLimit(ctx, ws)
	if err != nil {
		h.fail(w, err, "seat limit")
		return
	}
	used, err := h.q.SeatsUsed(ctx, ws, "")
	if err != nil {
		h.fail(w, err, "seats used")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"members": members, "invites": invites, "seat_limit": limit, "plan": plan,
		"seats_used": used, "me": middleware.UserID(ctx),
	})
}

func (h *TeamHandler) Invite(w http.ResponseWriter, r *http.Request) {
	if !h.adminNow(w, r, "invite people") {
		return
	}
	var body struct {
		Email string            `json:"email"`
		Role  database.UserRole `json:"role"`
	}
	if !jsonBody(w, r, &body) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 254 {
		writeError(w, http.StatusBadRequest, "enter a valid email address")
		return
	}
	if !teamRoles[body.Role] {
		writeError(w, http.StatusBadRequest, `role must be "admin", "editor" or "viewer"`)
		return
	}
	ctx := r.Context()
	ws := middleware.WorkspaceID(ctx)
	// ponytail: one workspace per account for now; multi-workspace accounts would lift this.
	switch _, err := h.q.FindUserByEmail(ctx, email); {
	case err == nil:
		writeError(w, http.StatusConflict, "this email already has a LeadEcho account, and an account can only be in one workspace for now")
		return
	case !errors.Is(err, pgx.ErrNoRows):
		h.fail(w, err, "find user")
		return
	}
	limit, _, err := h.seats.SeatLimit(ctx, ws)
	if err != nil {
		h.fail(w, err, "seat limit")
		return
	}
	raw, hash, err := auth.NewInviteToken()
	if err != nil {
		h.fail(w, err, "invite token")
		return
	}
	err = h.q.CreateInvite(ctx, ws, email, body.Role, hash, middleware.UserID(ctx), time.Now().Add(auth.InviteTTL), limit)
	switch {
	case errors.Is(err, database.ErrSeatLimit):
		writeJSON(w, http.StatusPaymentRequired, map[string]string{
			"error": fmt.Sprintf("your plan includes %d %s; upgrade to add more people", limit, plural(limit, "seat", "seats")),
			"code":  "seat_limit",
		})
		return
	case errors.Is(err, database.ErrInviteRateLimit):
		writeError(w, http.StatusTooManyRequests, fmt.Sprintf(
			"too many invites: up to %d a day, and wait %d minutes before re-sending to the same person",
			database.InvitesPerDay, int(database.InviteResendWindow.Minutes())))
		return
	case err != nil:
		h.fail(w, err, "create invite")
		return
	}
	inviter, workspace := h.names(ctx, ws)
	sent, err := h.auth.MailInvite(ctx, email, inviter, workspace, string(body.Role), raw)
	if err != nil {
		h.logger.Error().Err(err).Str("workspace_id", ws).Msg("send invite email")
	}
	resp := map[string]any{"email": email, "role": body.Role, "emailed": sent && err == nil}
	if !sent || err != nil {
		// No email went out: the admin shares the link themselves.
		resp["link"] = h.auth.InviteLink(raw)
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *TeamHandler) names(ctx context.Context, ws string) (inviter, workspace string) {
	if c := middleware.ClaimsFromContext(ctx); c != nil {
		inviter = c.Name
	}
	workspace = "a LeadEcho workspace"
	if w, err := h.q.GetWorkspace(ctx, ws); err == nil && w.Name != "" {
		workspace = w.Name
	}
	return inviter, workspace
}

func (h *TeamHandler) RevokeInvite(w http.ResponseWriter, r *http.Request) {
	if !h.adminNow(w, r, "cancel invites") {
		return
	}
	id, ok := idParam(w, r, "invite")
	if !ok {
		return
	}
	ok, err := h.q.RevokeInvite(r.Context(), middleware.WorkspaceID(r.Context()), id)
	if err != nil {
		h.fail(w, err, "revoke invite")
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "invite not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TeamHandler) SetRole(w http.ResponseWriter, r *http.Request) {
	if !h.adminNow(w, r, "change roles") {
		return
	}
	id, ok := idParam(w, r, "member")
	if !ok {
		return
	}
	var body struct {
		Role database.UserRole `json:"role"`
	}
	if !jsonBody(w, r, &body) {
		return
	}
	if !teamRoles[body.Role] {
		writeError(w, http.StatusBadRequest, `role must be "admin", "editor" or "viewer"`)
		return
	}
	err := h.q.SetMemberRole(r.Context(), middleware.WorkspaceID(r.Context()), id, body.Role)
	if h.memberErr(w, err, "set role") {
		return
	}
	h.auth.ForgetSession(id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TeamHandler) Remove(w http.ResponseWriter, r *http.Request) {
	if !h.adminNow(w, r, "remove people") {
		return
	}
	id, ok := idParam(w, r, "member")
	if !ok {
		return
	}
	if id == middleware.UserID(r.Context()) {
		writeError(w, http.StatusBadRequest, "you can't remove yourself")
		return
	}
	err := h.q.RemoveMember(r.Context(), middleware.WorkspaceID(r.Context()), id)
	if h.memberErr(w, err, "remove member") {
		return
	}
	h.auth.ForgetSession(id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// memberErr writes the response for a failed member change; reports whether it did.
func (h *TeamHandler) memberErr(w http.ResponseWriter, err error, what string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "member not found")
	case errors.Is(err, database.ErrLastAdmin):
		writeError(w, http.StatusConflict, "a workspace needs at least one admin")
	default:
		h.fail(w, err, what)
	}
	return true
}

func (h *TeamHandler) fail(w http.ResponseWriter, err error, what string) {
	h.logger.Error().Err(err).Msg("team: " + what)
	writeError(w, http.StatusInternalServerError, "something went wrong, please try again")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
