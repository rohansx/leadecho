package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"leadecho/internal/api/middleware"
	"leadecho/internal/crmsync"
	"leadecho/internal/database"
)

// validLeadStages is the set of accepted pipeline stages (mirrors the
// lead_stage enum in the database).
var validLeadStages = map[string]bool{
	"prospect": true, "qualified": true, "engaged": true,
	"converted": true, "lost": true,
}

type LeadHandler struct {
	q   *database.Queries
	crm *crmsync.Dispatcher
}

func NewLeadHandler(q *database.Queries, crm *crmsync.Dispatcher) *LeadHandler {
	return &LeadHandler{q: q, crm: crm}
}

type LeadResponse struct {
	ID             string          `json:"id"`
	WorkspaceID    string          `json:"workspace_id"`
	MentionID      *string         `json:"mention_id"`
	Stage          string          `json:"stage"`
	ContactName    *string         `json:"contact_name"`
	ContactEmail   *string         `json:"contact_email"`
	Company        *string         `json:"company"`
	Username       *string         `json:"username"`
	Platform       *string         `json:"platform"`
	ProfileURL     *string         `json:"profile_url"`
	EstimatedValue *int32          `json:"estimated_value"`
	Notes          *string         `json:"notes"`
	Tags           []string        `json:"tags"`
	Metadata       json.RawMessage `json:"metadata"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func leadToResponse(l database.Lead) LeadResponse {
	r := LeadResponse{
		ID:          l.ID,
		WorkspaceID: l.WorkspaceID,
		Stage:       string(l.Stage),
		Tags:        l.Tags,
		Metadata:    json.RawMessage(l.Metadata),
		CreatedAt:   l.CreatedAt,
		UpdatedAt:   l.UpdatedAt,
	}
	if l.MentionID.Valid {
		s := uuidBytesToString(l.MentionID.Bytes)
		r.MentionID = &s
	}
	if l.ContactName.Valid {
		r.ContactName = &l.ContactName.String
	}
	if l.ContactEmail.Valid {
		r.ContactEmail = &l.ContactEmail.String
	}
	if l.Company.Valid {
		r.Company = &l.Company.String
	}
	if l.Username.Valid {
		r.Username = &l.Username.String
	}
	if l.Platform.Valid {
		s := string(l.Platform.PlatformType)
		r.Platform = &s
	}
	if l.ProfileUrl.Valid {
		r.ProfileURL = &l.ProfileUrl.String
	}
	if l.EstimatedValue.Valid {
		r.EstimatedValue = &l.EstimatedValue.Int32
	}
	if l.Notes.Valid {
		r.Notes = &l.Notes.String
	}
	return r
}

func (h *LeadHandler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspaceID := middleware.WorkspaceID(ctx)

	limit := int32(50)
	offset := int32(0)
	limit = parseLimit(r, limit, maxPageSize)
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = int32(n)
		}
	}

	params := database.ListLeadsWithMentionParams{WorkspaceID: workspaceID, Lim: limit, Off: offset}
	if stage := r.URL.Query().Get("stage"); stage != "" {
		if !validLeadStages[stage] {
			writeError(w, http.StatusBadRequest, "invalid stage")
			return
		}
		params.Stage = database.NullLeadStage{LeadStage: database.LeadStage(stage), Valid: true}
	}

	rows, err := h.q.ListLeadsWithMention(ctx, params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list leads")
		return
	}

	resp := make([]LeadListItem, len(rows))
	for i, row := range rows {
		resp[i] = leadRowToListItem(row)
	}

	writeJSON(w, http.StatusOK, listResponse{
		Data:   resp,
		Total:  len(resp),
		Limit:  limit,
		Offset: offset,
	})
}

func (h *LeadHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	workspaceID := middleware.WorkspaceID(ctx)

	l, err := h.q.GetLead(ctx, database.GetLeadParams{
		ID:          id,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "lead not found")
		return
	}

	writeJSON(w, http.StatusOK, leadToResponse(l))
}

// ByMention (GET /leads/by-mention/{mentionId}) returns the lead made from a
// post, or null when the post is not in the pipeline yet.
func (h *LeadHandler) ByMention(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	l, err := h.q.GetLeadByMention(ctx, database.GetLeadByMentionParams{
		MentionID:   parseUUID(chi.URLParam(r, "mentionId")),
		WorkspaceID: middleware.WorkspaceID(ctx),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load lead")
		return
	}
	writeJSON(w, http.StatusOK, leadToResponse(l))
}

func (h *LeadHandler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspaceID := middleware.WorkspaceID(ctx)

	var body struct {
		MentionID      *string  `json:"mention_id"`
		Stage          string   `json:"stage"`
		ContactName    *string  `json:"contact_name"`
		ContactEmail   *string  `json:"contact_email"`
		Company        *string  `json:"company"`
		Username       *string  `json:"username"`
		Platform       *string  `json:"platform"`
		ProfileURL     *string  `json:"profile_url"`
		EstimatedValue *int32   `json:"estimated_value"`
		Notes          *string  `json:"notes"`
		Tags           []string `json:"tags"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if body.Stage == "" {
		body.Stage = "prospect"
	}
	if !validLeadStages[body.Stage] {
		writeError(w, http.StatusBadRequest, "invalid stage")
		return
	}
	if body.Tags == nil {
		body.Tags = []string{}
	}

	params := database.CreateLeadParams{
		WorkspaceID: workspaceID,
		Stage:       database.LeadStage(body.Stage),
		Tags:        body.Tags,
		Metadata:    []byte("{}"),
	}
	if body.MentionID != nil {
		params.MentionID = parseUUID(*body.MentionID)
	}
	if body.ContactName != nil {
		params.ContactName = pgtype.Text{String: *body.ContactName, Valid: true}
	}
	if body.ContactEmail != nil {
		params.ContactEmail = pgtype.Text{String: *body.ContactEmail, Valid: true}
	}
	if body.Company != nil {
		params.Company = pgtype.Text{String: *body.Company, Valid: true}
	}
	if body.Username != nil {
		params.Username = pgtype.Text{String: *body.Username, Valid: true}
	}
	if body.Platform != nil {
		params.Platform = database.NullPlatformType{
			PlatformType: database.PlatformType(*body.Platform),
			Valid:        true,
		}
	}
	if body.ProfileURL != nil {
		params.ProfileUrl = pgtype.Text{String: *body.ProfileURL, Valid: true}
	}
	if body.EstimatedValue != nil {
		params.EstimatedValue = pgtype.Int4{Int32: *body.EstimatedValue, Valid: true}
	}
	if body.Notes != nil {
		params.Notes = pgtype.Text{String: *body.Notes, Valid: true}
	}

	l, err := h.q.CreateLead(ctx, params)
	if isUniqueViolation(err) { // one lead per post (leads_mention_id_unique)
		writeError(w, http.StatusConflict, "this post is already a lead")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create lead")
		return
	}

	h.crm.Emit(workspaceID, crmsync.Event{Type: crmsync.EventLeadCreated, LeadID: l.ID})
	writeJSON(w, http.StatusCreated, leadToResponse(l))
}

func (h *LeadHandler) UpdateStage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	workspaceID := middleware.WorkspaceID(ctx)

	var body struct {
		Stage string `json:"stage"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if !validLeadStages[body.Stage] {
		writeError(w, http.StatusBadRequest, "invalid stage")
		return
	}

	existing, err := h.q.GetLead(ctx, database.GetLeadParams{ID: id, WorkspaceID: workspaceID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "lead not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load lead")
		return
	}

	l, err := h.q.UpdateLeadStage(ctx, database.UpdateLeadStageParams{
		Stage:       database.LeadStage(body.Stage),
		ID:          id,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "lead not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update lead")
		return
	}

	if existing.Stage != l.Stage {
		_, _ = h.q.CreateLeadEvent(ctx, database.CreateLeadEventParams{
			LeadID:        l.ID,
			PreviousStage: database.NullLeadStage{LeadStage: existing.Stage, Valid: true},
			NewStage:      l.Stage,
			ChangedBy:     parseUUID(middleware.UserID(ctx)),
			Notes:         pgtype.Text{String: "stage_updated", Valid: true},
		})
		h.crm.Emit(workspaceID, crmsync.Event{Type: crmsync.EventLeadStageChanged, LeadID: l.ID, PrevStage: string(existing.Stage)})
	}

	writeJSON(w, http.StatusOK, leadToResponse(l))
}

func (h *LeadHandler) Counts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workspaceID := middleware.WorkspaceID(ctx)

	counts, err := h.q.CountLeadsByStage(ctx, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count leads")
		return
	}

	type countItem struct {
		Status string `json:"status"`
		Count  int32  `json:"count"`
	}
	resp := make([]countItem, len(counts))
	for i, c := range counts {
		resp[i] = countItem{Status: string(c.Stage), Count: c.Count}
	}

	writeJSON(w, http.StatusOK, resp)
}

func parseUUID(s string) pgtype.UUID {
	var u pgtype.UUID
	// Require the canonical 8-4-4-4-12 form with dashes in the right spots, and
	// reject any non-hex digit — otherwise garbage like a 36-char non-hex string
	// would pass and later fail a uuid cast in the DB with a generic 500.
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return u
	}
	hexVal := func(c byte) (byte, bool) {
		switch {
		case '0' <= c && c <= '9':
			return c - '0', true
		case 'a' <= c && c <= 'f':
			return c - 'a' + 10, true
		case 'A' <= c && c <= 'F':
			return c - 'A' + 10, true
		}
		return 0, false
	}
	dst := 0
	for i := 0; i < len(s); i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue // dash positions (already validated above)
		}
		hi, ok1 := hexVal(s[i])
		lo, ok2 := hexVal(s[i+1])
		if !ok1 || !ok2 {
			return pgtype.UUID{} // non-hex digit → invalid
		}
		u.Bytes[dst] = hi<<4 | lo
		dst++
		i++
	}
	u.Valid = true
	return u
}
