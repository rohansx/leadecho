package handler

// market talk (GET /market): non-lead posts the noise filter labelled as a
// news story being retold or a competitor promoting itself, grouped.

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"leadecho/internal/api/middleware"
	"leadecho/internal/database"
)

const (
	marketWindow     = 14 * 24 * time.Hour
	marketMaxPosts   = 300
	marketStoryPosts = 5
	marketCompPosts  = 3
	marketMinRetells = 2 // one post is not a story people are sharing
)

type MarketHandler struct {
	q      *database.Queries
	logger zerolog.Logger
}

func NewMarketHandler(q *database.Queries, logger zerolog.Logger) *MarketHandler {
	return &MarketHandler{q: q, logger: logger}
}

type marketGroup struct {
	Name      string                `json:"name"`
	Count     int                   `json:"count"`
	Platforms []string              `json:"platforms,omitempty"`
	FirstAt   time.Time             `json:"first_at"`
	LastAt    time.Time             `json:"last_at"`
	Posts     []database.MarketPost `json:"posts"`
}

type marketResponse struct {
	WindowDays  int           `json:"window_days"`
	Stories     []marketGroup `json:"stories"`
	Competitors []marketGroup `json:"competitors"`
}

// Get (GET /market).
func (h *MarketHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), middleware.WorkspaceID(r.Context())
	posts, err := h.q.ListMarketPosts(ctx, ws, time.Now().Add(-marketWindow), marketMaxPosts)
	if err != nil {
		h.logger.Error().Err(err).Msg("market: list posts")
		writeError(w, http.StatusInternalServerError, "failed to load market talk")
		return
	}
	writeJSON(w, http.StatusOK, marketResponse{
		WindowDays:  int(marketWindow / (24 * time.Hour)),
		Stories:     groupMarket(posts, "news", marketMinRetells, marketStoryPosts),
		Competitors: groupMarket(posts, "competitor", 1, marketCompPosts),
	})
}

// groupMarket groups posts of one kind by name (case-insensitively; the
// first spelling seen wins), keeps groups of at least minCount posts with up to
// keep newest posts each, most posts first. posts arrive newest first.
func groupMarket(posts []database.MarketPost, kind string, minCount, keep int) []marketGroup {
	byKey := map[string]*marketGroup{}
	var order []string
	for _, p := range posts {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if p.Kind != kind || key == "" {
			continue
		}
		g := byKey[key]
		if g == nil {
			g = &marketGroup{Name: strings.TrimSpace(p.Name), FirstAt: p.At, LastAt: p.At}
			byKey[key] = g
			order = append(order, key)
		}
		g.Count++
		if len(g.Posts) < keep {
			g.Posts = append(g.Posts, p)
		}
		if !slices.Contains(g.Platforms, p.Platform) {
			g.Platforms = append(g.Platforms, p.Platform)
		}
		if p.At.Before(g.FirstAt) {
			g.FirstAt = p.At
		}
		if p.At.After(g.LastAt) {
			g.LastAt = p.At
		}
	}
	out := []marketGroup{}
	for _, k := range order {
		if g := byKey[k]; g.Count >= minCount {
			out = append(out, *g)
		}
	}
	slices.SortStableFunc(out, func(a, b marketGroup) int { return b.Count - a.Count })
	return out
}
