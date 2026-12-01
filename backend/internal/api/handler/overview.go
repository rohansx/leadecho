package handler

// overview: one page with what happened, who to reply to, what to do about
// demand, what competitors did, and which sources and keywords are not
// working. Every section links into the page it summarises.

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/rs/zerolog"

	"leadecho/internal/api/middleware"
	"leadecho/internal/billing"
	"leadecho/internal/database"
	"leadecho/internal/demand"
)

const (
	overviewWeek     = 7 * 24 * time.Hour
	overviewWindow   = 14 * 24 * time.Hour // sources, keywords and competitor moves
	overviewReplies  = 5
	overviewIdleKeys = 10
	overviewThemes   = 5
)

type OverviewHandler struct {
	q       *database.Queries
	demand  demand.Store
	credits *billing.Credits
	logger  zerolog.Logger
}

func NewOverviewHandler(q *database.Queries, credits *billing.Credits, logger zerolog.Logger) *OverviewHandler {
	return &OverviewHandler{q: q, demand: demand.DBStore{Q: q}, credits: credits, logger: logger}
}

type overviewMove struct {
	ID         string    `json:"id"`
	Competitor string    `json:"competitor"`
	Title      string    `json:"title"`
	Impact     string    `json:"impact"`
	Action     string    `json:"action"`
	Importance string    `json:"importance"`
	HappenedAt time.Time `json:"happened_at"`
}

type overviewResponse struct {
	GeneratedAt time.Time `json:"generated_at"`
	Happened    struct {
		LeadsThisWeek int                    `json:"leads_this_week"`
		LeadsLastWeek int                    `json:"leads_last_week"`
		Waiting       int                    `json:"waiting"`      // unanswered leads this week
		DraftsReady   int                    `json:"drafts_ready"` // of those, with a draft
		NewAsks       int                    `json:"new_asks"`     // demand asks this week, all themes
		Themes        []demand.PlanTheme     `json:"themes"`       // most new asks this week
		Moves         []overviewMove         `json:"moves"`
		Locked        []string               `json:"locked_platforms"` // keywords target them, the plan can't search them
		ByPlatform    []database.SourceYield `json:"by_platform"`      // this week
	} `json:"happened"`
	ReplyNow []database.OverviewLead `json:"reply_now"`
	// People worth knowing: the workspace's buyers with nothing open yet.
	People  []database.OverviewLead `json:"people"`
	Plan    demand.Plan             `json:"plan"`
	Sources struct {
		WindowDays int                    `json:"window_days"`
		Yield      []database.SourceYield `json:"yield"`
		Idle       []database.IdleKeyword `json:"idle_keywords"` // the noisiest first, capped
		IdleCount  int                    `json:"idle_count"`
	} `json:"sources"`
}

// Get (GET /overview).
func (h *OverviewHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx, ws, now := r.Context(), middleware.WorkspaceID(r.Context()), time.Now()
	var out overviewResponse
	out.GeneratedAt = now
	out.Sources.WindowDays = int(overviewWindow / (24 * time.Hour))
	minScore, err := h.q.LeadMinScoreFor(ctx, ws)
	if err != nil {
		h.warn(err, ws, "lead line")
		minScore = database.LeadMinScore
	}
	h.leads(ctx, ws, now, minScore, &out)
	h.demandPlan(ctx, ws, now, &out)
	h.moves(ctx, ws, now, &out)
	h.locked(ctx, ws, &out)
	writeJSON(w, http.StatusOK, out)
}

func (h *OverviewHandler) warn(err error, ws, what string) {
	h.logger.Warn().Err(err).Str("workspace_id", ws).Msg("overview: " + what)
}

func (h *OverviewHandler) leads(ctx context.Context, ws string, now time.Time, minScore float64, out *overviewResponse) {
	if l, err := h.q.ListOverviewLeads(ctx, ws, now.Add(-overviewWeek), minScore, overviewReplies); err != nil {
		h.warn(err, ws, "leads")
	} else {
		out.ReplyNow = l
	}
	if p, err := h.q.ListPeopleToKnow(ctx, ws, now.Add(-overviewWindow), minScore, overviewReplies); err != nil {
		h.warn(err, ws, "people")
	} else {
		out.People = p
	}
	if n, d, err := h.q.CountOverviewWaiting(ctx, ws, now.Add(-overviewWeek), minScore); err != nil {
		h.warn(err, ws, "waiting")
	} else {
		out.Happened.Waiting, out.Happened.DraftsReady = n, d
	}
	// Last week is the window minus this week: shown only when both loaded.
	week, err := h.q.ListSourceYield(ctx, ws, now.Add(-overviewWeek), minScore)
	if err != nil {
		h.warn(err, ws, "source yield")
		return
	}
	out.Happened.ByPlatform = week
	out.Happened.LeadsThisWeek = leadsIn(week)
	window, err := h.q.ListSourceYield(ctx, ws, now.Add(-overviewWindow), minScore)
	if err != nil {
		h.warn(err, ws, "source yield")
		return
	}
	out.Sources.Yield = window
	out.Happened.LeadsLastWeek = leadsIn(window) - out.Happened.LeadsThisWeek
	// A keyword that has run a week without a lead counts; a newer one is
	// still getting its first results.
	idle, err := h.q.ListIdleKeywords(ctx, ws, now.Add(-overviewWindow), now.Add(-overviewWeek), minScore)
	if err != nil {
		h.warn(err, ws, "idle keywords")
		return
	}
	out.Sources.IdleCount = len(idle)
	out.Sources.Idle = idle[:min(len(idle), overviewIdleKeys)]
}

func leadsIn(ys []database.SourceYield) int {
	n := 0
	for _, y := range ys {
		n += y.Leads
	}
	return n
}

func (h *OverviewHandler) demandPlan(ctx context.Context, ws string, now time.Time, out *overviewResponse) {
	state, err := h.demand.LoadState(ctx, ws)
	if err != nil {
		h.warn(err, ws, "demand")
		return
	}
	themes, _ := demand.Fold(state.View(now))
	out.Plan = demand.BuildPlan(themes, state.Improvements)
	out.Happened.Themes = growingThemes(themes, overviewThemes)
	for _, t := range themes {
		out.Happened.NewAsks += t.NewThisWeek
	}
}

// growingThemes returns the themes with the most new asks this week.
func growingThemes(themes []demand.ThemeView, n int) []demand.PlanTheme {
	var out []demand.PlanTheme
	for _, t := range themes {
		if t.NewThisWeek > 0 {
			out = append(out, demand.PlanTheme{ID: t.ID, Title: t.Title, Coverage: t.Coverage, People: t.People, NewThisWeek: t.NewThisWeek})
		}
	}
	slices.SortStableFunc(out, func(a, b demand.PlanTheme) int { return b.NewThisWeek - a.NewThisWeek })
	return out[:min(len(out), n)]
}

func (h *OverviewHandler) moves(ctx context.Context, ws string, now time.Time, out *overviewResponse) {
	rows, err := h.q.ListCompetitorMovesBetween(ctx, database.ListCompetitorMovesBetweenParams{
		WorkspaceID: ws, FromAt: now.Add(-overviewWindow), ToAt: now,
	})
	if err != nil {
		h.warn(err, ws, "competitor moves")
		return
	}
	for _, m := range rows {
		out.Happened.Moves = append(out.Happened.Moves, overviewMove{
			ID: m.ID, Competitor: m.CompetitorName, Title: m.Title, Impact: m.Impact,
			Action: m.Action, Importance: m.Importance, HappenedAt: m.HappenedAt,
		})
	}
}

func (h *OverviewHandler) locked(ctx context.Context, ws string, out *overviewResponse) {
	locked := h.credits.LockedPlatforms(ctx, ws)
	if len(locked) == 0 {
		return
	}
	kws, err := h.q.ListActiveKeywords(ctx, ws)
	if err != nil {
		h.warn(err, ws, "keywords")
		return
	}
	seen := map[string]bool{}
	var platforms []string
	for _, k := range kws {
		for _, p := range k.Platforms {
			if !seen[p] {
				seen[p] = true
				platforms = append(platforms, p)
			}
		}
	}
	out.Happened.Locked = lockedIn(locked, platforms)
}
