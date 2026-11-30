package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"

	"leadecho/internal/api/middleware"
	"leadecho/internal/auth"
	"leadecho/internal/database"
)

// teamAuth is the slice of auth.EmailHandler the team endpoints use.
type teamAuth interface {
	InviteLink(raw string) string
	MailInvite(ctx context.Context, to, inviter, workspace, raw string) (bool, error)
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
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "only workspace admins can invite people")
		return
	}
	var body struct {
		Email string            `json:"email"`
		Role  database.UserRole `json:"role"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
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
	if limit > 0 {
		used, err := h.q.SeatsUsed(ctx, ws, email)
		if err != nil {
			h.fail(w, err, "seats used")
			return
		}
		if used >= limit {
			writeJSON(w, http.StatusPaymentRequired, map[string]string{
				"error": fmt.Sprintf("your plan includes %d %s; upgrade to add more people", limit, plural(limit, "seat", "seats")),
				"code":  "seat_limit",
			})
			return
		}
	}
	raw, hash, err := auth.NewInviteToken()
	if err != nil {
		h.fail(w, err, "invite token")
		return
	}
	if _, err := h.q.UpsertInvite(ctx, ws, email, body.Role, hash, middleware.UserID(ctx), time.Now().Add(auth.InviteTTL)); err != nil {
		h.fail(w, err, "create invite")
		return
	}
	inviter, workspace := h.names(ctx, ws)
	sent, err := h.auth.MailInvite(ctx, email, inviter, workspace, raw)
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
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "only workspace admins can cancel invites")
		return
	}
	ok, err := h.q.RevokeInvite(r.Context(), middleware.WorkspaceID(r.Context()), chi.URLParam(r, "id"))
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
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "only workspace admins can change roles")
		return
	}
	var body struct {
		Role database.UserRole `json:"role"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || !teamRoles[body.Role] {
		writeError(w, http.StatusBadRequest, `role must be "admin", "editor" or "viewer"`)
		return
	}
	id := chi.URLParam(r, "id")
	err := h.q.SetMemberRole(r.Context(), middleware.WorkspaceID(r.Context()), id, body.Role)
	if h.memberErr(w, err, "set role") {
		return
	}
	h.auth.ForgetSession(id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *TeamHandler) Remove(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "only workspace admins can remove people")
		return
	}
	id := chi.URLParam(r, "id")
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
