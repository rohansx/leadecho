package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"leadecho/internal/api/middleware"
	"leadecho/internal/billing"
	"leadecho/internal/cadence"
	"leadecho/internal/database"
)

// validKeywordPlatforms must equal the platform_type enum exactly: keywords.platforms
// is platform_type[], so an unknown value fails the enum cast at insert time (a 500)
// — hence we validate before the DB call. validMatchTypes mirrors the match strategies
// the UI offers; the signal matcher (internal/monitor/filter.go) treats everything but
// "exact" as a contains match.
var (
	validKeywordPlatforms = map[string]bool{
		"reddit": true, "hackernews": true, "devto": true, "lobsters": true,
		"indiehackers": true, "twitter": true, "linkedin": true, "quora": true,
		"exa": true, "googlenews": true,
		"bluesky": true, // sources
		"github":  true, "stackexchange": true,
	}
	validMatchTypes = map[string]bool{"contains": true, "broad": true, "exact": true, "phrase": true}
)

// isUniqueViolation reports whether err is a Postgres unique-constraint violation.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type KeywordHandler struct {
	q       *database.Queries
	credits *billing.Credits // billing: plan keyword limits
}

// SetCredits enforces the plan's active-keyword limit.
func (h *KeywordHandler) SetCredits(c *billing.Credits) { h.credits = c }

// keywordLimitReached writes a 403 when one more active keyword is over the plan limit.
func (h *KeywordHandler) keywordLimitReached(w http.ResponseWriter, r *http.Request, wsID string) bool {
	ok, limit, err := h.credits.CanAddKeyword(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check plan limits")
		return true
	}
	if !ok {
		writeError(w, http.StatusForbidden, fmt.Sprintf("your plan allows %d active keywords: upgrade, or switch one off first", limit))
		return true
	}
	return false
}

func NewKeywordHandler(q *database.Queries) *KeywordHandler {
	return &KeywordHandler{q: q}
}

type KeywordResponse struct {
	ID            string   `json:"id"`
	WorkspaceID   string   `json:"workspace_id"`
	Term          string   `json:"term"`
	Platforms     []string `json:"platforms"`
	IsActive      bool     `json:"is_active"`
	MatchType     string   `json:"match_type"`
	NegativeTerms []string `json:"negative_terms"`
	Subreddits    []string `json:"subreddits"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
	// Yield is what the keyword brought in lately (list only; absent when it
	// could not be loaded).
	Yield *keywordYield `json:"yield,omitempty"`
}

// keywordYield is a keyword's results over the last Days days, across its
// platforms: "535 posts, 0 leads".
type keywordYield struct {
	cadence.Yield
	Days int `json:"days"`
	// LowYield: many posts and not one lead. The customer may want to pause it.
	LowYield bool `json:"low_yield"`
	// ThrottledPlatforms are searched once a day until they produce a lead.
	ThrottledPlatforms []string `json:"throttled_platforms"`
}

// keywordYields totals the per-platform rows by keyword id.
func keywordYields(rows []database.KeywordYield) map[string]keywordYield {
	out := map[string]keywordYield{}
	for _, r := range rows {
		one := cadence.Yield{Posts: r.Posts, Judged: r.Judged, Passed: r.Passed, Leads: r.Leads, Asks: r.Asks}
		y := out[r.KeywordID]
		y.Yield = y.Yield.Add(one)
		if one.Throttled() {
			y.ThrottledPlatforms = append(y.ThrottledPlatforms, r.Platform)
		}
		out[r.KeywordID] = y
	}
	for id, y := range out {
		y.LowYield = y.Yield.LowYield()
		out[id] = y
	}
	return out
}

func toKeywordResponse(id, wsID, term string, platforms []string, isActive bool, matchType string, negTerms, subreddits []string, createdAt, updatedAt time.Time) KeywordResponse {
	return KeywordResponse{
		ID:            id,
		WorkspaceID:   wsID,
		Term:          term,
		Platforms:     platforms,
		IsActive:      isActive,
		MatchType:     matchType,
		NegativeTerms: negTerms,
		Subreddits:    subreddits,
		CreatedAt:     createdAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:     updatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func (h *KeywordHandler) List(w http.ResponseWriter, r *http.Request) {
	wsID := middleware.WorkspaceID(r.Context())
	keywords, err := h.q.ListKeywords(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list keywords")
		return
	}
	// The yield is extra: the list still loads when it cannot be counted.
	var yields map[string]keywordYield
	if rows, err := h.q.ListKeywordYield(r.Context(), wsID, time.Now().Add(-cadence.YieldWindow)); err == nil {
		yields = keywordYields(rows)
	}
	resp := make([]KeywordResponse, len(keywords))
	for i, k := range keywords {
		resp[i] = toKeywordResponse(k.ID, k.WorkspaceID, k.Term, k.Platforms, k.IsActive, k.MatchType, k.NegativeTerms, k.Subreddits, k.CreatedAt, k.UpdatedAt)
		if yields != nil {
			y := yields[k.ID] // zero when the keyword stored nothing: "0 posts"
			y.Days = int(cadence.YieldWindow.Hours() / 24)
			if y.ThrottledPlatforms == nil {
				y.ThrottledPlatforms = []string{}
			}
			resp[i].Yield = &y
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *KeywordHandler) Get(w http.ResponseWriter, r *http.Request) {
	wsID := middleware.WorkspaceID(r.Context())
	id := chi.URLParam(r, "id")
	k, err := h.q.GetKeyword(r.Context(), database.GetKeywordParams{ID: id, WorkspaceID: wsID})
	if err != nil {
		writeError(w, http.StatusNotFound, "keyword not found")
		return
	}
	writeJSON(w, http.StatusOK, toKeywordResponse(k.ID, k.WorkspaceID, k.Term, k.Platforms, k.IsActive, k.MatchType, k.NegativeTerms, k.Subreddits, k.CreatedAt, k.UpdatedAt))
}

func (h *KeywordHandler) Create(w http.ResponseWriter, r *http.Request) {
	wsID := middleware.WorkspaceID(r.Context())

	var body struct {
		Term          string   `json:"term"`
		ProfileID     string   `json:"profile_id"`
		Platforms     []string `json:"platforms"`
		MatchType     string   `json:"match_type"`
		NegativeTerms []string `json:"negative_terms"`
		Subreddits    []string `json:"subreddits"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	body.Term = strings.TrimSpace(body.Term)
	if body.Term == "" {
		writeError(w, http.StatusBadRequest, "term is required")
		return
	}
	if body.MatchType == "" {
		body.MatchType = "contains"
	}
	if !validMatchTypes[body.MatchType] {
		writeError(w, http.StatusBadRequest, "invalid match_type")
		return
	}
	if body.Platforms == nil {
		body.Platforms = []string{"hackernews", "reddit", "twitter", "linkedin"}
	}
	if len(body.Platforms) == 0 {
		writeError(w, http.StatusBadRequest, "at least one platform is required")
		return
	}
	for _, p := range body.Platforms {
		if !validKeywordPlatforms[p] {
			writeError(w, http.StatusBadRequest, "invalid platform: "+p)
			return
		}
	}
	if body.NegativeTerms == nil {
		body.NegativeTerms = []string{}
	}
	if body.Subreddits == nil {
		body.Subreddits = []string{}
	}

	// Resolve profile_id: use the explicit value if provided, otherwise the
	// workspace's buyer listener (never the brand-mention one if another exists).
	profileID := strings.TrimSpace(body.ProfileID)
	if profileID == "" {
		profiles, err := h.q.ListActiveMonitoringProfiles(r.Context(), wsID)
		if err != nil || len(profiles) == 0 {
			writeError(w, http.StatusBadRequest, "no active monitoring profile found — create one first")
			return
		}
		profileID = database.DefaultKeywordProfile(profiles)
	}

	if h.keywordLimitReached(w, r, wsID) {
		return
	}
	k, err := h.q.CreateKeyword(r.Context(), database.CreateKeywordParams{
		WorkspaceID:   wsID,
		ProfileID:     profileID,
		Term:          body.Term,
		Platforms:     body.Platforms,
		IsActive:      true,
		MatchType:     body.MatchType,
		NegativeTerms: body.NegativeTerms,
		Subreddits:    body.Subreddits,
	})
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "keyword already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create keyword")
		return
	}
	writeJSON(w, http.StatusCreated, toKeywordResponse(k.ID, k.WorkspaceID, k.Term, k.Platforms, k.IsActive, k.MatchType, k.NegativeTerms, k.Subreddits, k.CreatedAt, k.UpdatedAt))
}

func (h *KeywordHandler) Update(w http.ResponseWriter, r *http.Request) {
	wsID := middleware.WorkspaceID(r.Context())
	id := chi.URLParam(r, "id")

	var body struct {
		Term          string   `json:"term"`
		Platforms     []string `json:"platforms"`
		IsActive      *bool    `json:"is_active"`
		MatchType     string   `json:"match_type"`
		NegativeTerms []string `json:"negative_terms"`
		Subreddits    []string `json:"subreddits"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	// Validate the same way Create does, but only for fields actually supplied.
	if body.MatchType != "" && !validMatchTypes[body.MatchType] {
		writeError(w, http.StatusBadRequest, "invalid match_type")
		return
	}
	for _, p := range body.Platforms {
		if !validKeywordPlatforms[p] {
			writeError(w, http.StatusBadRequest, "invalid platform: "+p)
			return
		}
	}

	existing, err := h.q.GetKeyword(r.Context(), database.GetKeywordParams{ID: id, WorkspaceID: wsID})
	if err != nil {
		writeError(w, http.StatusNotFound, "keyword not found")
		return
	}

	term := existing.Term
	if body.Term != "" {
		term = body.Term
	}
	matchType := existing.MatchType
	if body.MatchType != "" {
		matchType = body.MatchType
	}
	isActive := existing.IsActive
	if body.IsActive != nil {
		if *body.IsActive && !existing.IsActive && h.keywordLimitReached(w, r, wsID) {
			return
		}
		isActive = *body.IsActive
	}

	platforms := existing.Platforms
	if body.Platforms != nil {
		platforms = body.Platforms
	}

	negativeTerms := existing.NegativeTerms
	if body.NegativeTerms != nil {
		negativeTerms = body.NegativeTerms
	}

	subreddits := existing.Subreddits
	if body.Subreddits != nil {
		subreddits = body.Subreddits
	}

	k, err := h.q.UpdateKeyword(r.Context(), database.UpdateKeywordParams{
		ID:            id,
		WorkspaceID:   wsID,
		Term:          term,
		Platforms:     platforms,
		IsActive:      isActive,
		MatchType:     matchType,
		NegativeTerms: negativeTerms,
		Subreddits:    subreddits,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update keyword")
		return
	}
	writeJSON(w, http.StatusOK, toKeywordResponse(k.ID, k.WorkspaceID, k.Term, k.Platforms, k.IsActive, k.MatchType, k.NegativeTerms, k.Subreddits, k.CreatedAt, k.UpdatedAt))
}

func (h *KeywordHandler) Delete(w http.ResponseWriter, r *http.Request) {
	wsID := middleware.WorkspaceID(r.Context())
	id := chi.URLParam(r, "id")
	if !parseUUID(id).Valid {
		writeError(w, http.StatusBadRequest, "invalid keyword id")
		return
	}
	// Confirm the keyword exists in this workspace so we return 404 (not a false
	// "deleted") for non-existent or cross-workspace ids.
	if _, err := h.q.GetKeyword(r.Context(), database.GetKeywordParams{ID: id, WorkspaceID: wsID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "keyword not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete keyword")
		return
	}
	if err := h.q.DeleteKeyword(r.Context(), database.DeleteKeywordParams{ID: id, WorkspaceID: wsID}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete keyword")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
