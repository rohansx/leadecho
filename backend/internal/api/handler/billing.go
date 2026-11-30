package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog"

	"leadecho/internal/api/middleware"
	"leadecho/internal/billing"
	"leadecho/internal/database"
)

type billingEvents interface {
	HandleEvent(ctx context.Context, e billing.Event) error
}

// BillingHandler: plan + credit balance, Dodo checkout/portal, Dodo webhooks.
type BillingHandler struct {
	q             *database.Queries
	credits       *billing.Credits
	dodo          *billing.Dodo // nil: billing not configured
	events        billingEvents
	webhookSecret string
	logger        zerolog.Logger
}

func NewBillingHandler(q *database.Queries, credits *billing.Credits, dodo *billing.Dodo, events billingEvents, webhookSecret string, logger zerolog.Logger) *BillingHandler {
	return &BillingHandler{q: q, credits: credits, dodo: dodo, events: events, webhookSecret: webhookSecret, logger: logger}
}

// Get returns the workspace's plan, balance, limits, 30-day usage and the catalog.
func (h *BillingHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID := middleware.WorkspaceID(ctx)
	st, err := h.q.GetBillingState(ctx, wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load billing")
		return
	}
	used, _ := h.q.CountWorkspaceKeywords(ctx, wsID)
	usage, _ := h.q.CreditUsageSince(ctx, database.CreditUsageSinceParams{WorkspaceID: wsID, Since: pgtype.Date{Time: time.Now().AddDate(0, 0, -30), Valid: true}})
	if usage == nil {
		usage = []database.CreditUsageSinceRow{}
	}
	var renews *time.Time
	if st.PlanRenewsAt.Valid {
		renews = &st.PlanRenewsAt.Time
	}
	prospectStored, err := h.q.GetWorkspaceSettingsKey(ctx, wsID, billing.ProspectDailyKey)
	prospectDaily := err == nil && billing.ProspectDaily(st.Plan, h.credits.Enforced(), prospectStored)
	writeJSON(w, http.StatusOK, map[string]any{
		"prospect_daily":      prospectDaily,
		"prospect_allowed":    billing.ProspectAllowed(st.Plan, h.credits.Enforced()),
		"prospect_daily_plan": billing.ProspectDailyPlan,
		"plan":                st.Plan,
		"plan_source":         st.PlanSource,
		"trial_days":          billing.TrialDays,
		"trial_credits":       billing.TrialCredits,
		"credit_balance":      st.CreditBalance,
		"keyword_limit":       st.KeywordLimit,
		"keywords_used":       used,
		"plan_renews_at":      renews,
		"has_portal":          st.DodoCustomerID.Valid && h.dodo != nil,
		"usage_30d":           usage,
		"plans":               billing.Plans,
		"topup":               map[string]int{"credits": billing.TopupCredits, "price_cents": billing.TopupPriceCents},
		"costs": map[string]int{
			"post": billing.CostPost, "search": billing.CostSearch, "draft": billing.CostDraft, "chat": billing.CostChat,
		},
		"enforced": h.credits.Enforced(),
		// Platforms the plan can't search; the app shows them locked.
		"locked_platforms": lockedList(h.credits.Enforced(), st.Plan, st.PaidData),
		"can_checkout":     h.dodo != nil,
		"checkout_items":   checkoutItems(h.dodo),
	})
}

// SetProspectDaily switches the daily prospect scan on or off. Admins only;
// switching it on needs the Pro plan.
func (h *BillingHandler) SetProspectDaily(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := middleware.ClaimsFromContext(ctx)
	if c == nil || c.Role != "admin" {
		writeError(w, http.StatusForbidden, "only workspace admins can change this")
		return
	}
	var body struct {
		On *bool `json:"on"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || body.On == nil {
		writeError(w, http.StatusBadRequest, `body must be {"on": true|false}`)
		return
	}
	wsID := middleware.WorkspaceID(ctx)
	st, err := h.q.GetBillingState(ctx, wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load billing")
		return
	}
	if *body.On && !billing.ProspectAllowed(st.Plan, h.credits.Enforced()) {
		writeError(w, http.StatusPaymentRequired, "daily prospecting is part of the Pro plan")
		return
	}
	raw := []byte("false")
	if *body.On {
		raw = []byte("true")
	}
	if err := h.q.SetWorkspaceSettingsKey(ctx, wsID, billing.ProspectDailyKey, raw); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"prospect_daily": *body.On})
}

// Checkout starts a Dodo hosted checkout for a plan or a top-up. Admins only.
func (h *BillingHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	if h.dodo == nil {
		writeError(w, http.StatusServiceUnavailable, "billing is not configured")
		return
	}
	c := middleware.ClaimsFromContext(r.Context())
	if c == nil || c.Role != "admin" {
		writeError(w, http.StatusForbidden, "only workspace admins can change billing")
		return
	}
	var body struct {
		Item string `json:"item"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil || !slices.Contains(billing.CheckoutItems, body.Item) {
		writeError(w, http.StatusBadRequest, `item must be "solo", "starter", "pro" or "topup"`)
		return
	}
	if !h.dodo.Sells(body.Item) {
		writeError(w, http.StatusBadRequest, body.Item+" is not available yet")
		return
	}
	customerID := ""
	if h.q != nil {
		if st, err := h.q.GetBillingState(r.Context(), c.WorkspaceID); err == nil && st.DodoCustomerID.Valid {
			customerID = st.DodoCustomerID.String
		}
	}
	url, err := h.dodo.Checkout(r.Context(), billing.CheckoutRequest{
		Item: body.Item, WorkspaceID: c.WorkspaceID, CustomerID: customerID, Email: c.Email, Name: c.Name,
	})
	if err != nil {
		h.logger.Error().Err(err).Str("workspace_id", c.WorkspaceID).Msg("billing: checkout failed")
		writeError(w, http.StatusBadGateway, "could not start checkout, please try again")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"checkout_url": url})
}

// lockedList: the plan's locked platforms, sorted ([] on self-host).
func lockedList(enforced bool, plan string, paidData bool) []string {
	out := []string{}
	if enforced {
		for p := range billing.LockedFor(plan, paidData) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// checkoutItems: the items this server can sell (a plan without a Dodo
// product, e.g. Solo before DODO_PRODUCT_SOLO is set, is left out).
func checkoutItems(d *billing.Dodo) []string {
	out := []string{}
	for _, it := range billing.CheckoutItems {
		if d.Sells(it) {
			out = append(out, it)
		}
	}
	return out
}

// Portal returns a Dodo customer-portal link (manage plan, card, invoices).
func (h *BillingHandler) Portal(w http.ResponseWriter, r *http.Request) {
	if h.dodo == nil {
		writeError(w, http.StatusServiceUnavailable, "billing is not configured")
		return
	}
	c := middleware.ClaimsFromContext(r.Context())
	if c == nil || c.Role != "admin" {
		writeError(w, http.StatusForbidden, "only workspace admins can change billing")
		return
	}
	st, err := h.q.GetBillingState(r.Context(), c.WorkspaceID)
	if err != nil || !st.DodoCustomerID.Valid {
		writeError(w, http.StatusNotFound, "no billing account yet: choose a plan first")
		return
	}
	link, err := h.dodo.PortalLink(r.Context(), st.DodoCustomerID.String)
	if err != nil {
		h.logger.Error().Err(err).Str("workspace_id", c.WorkspaceID).Msg("billing: portal link failed")
		writeError(w, http.StatusBadGateway, "could not open the billing portal, please try again")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": link})
}

// Webhook receives Dodo events. Public route: trust comes only from the signature.
func (h *BillingHandler) Webhook(w http.ResponseWriter, r *http.Request) {
	if h.events == nil || h.webhookSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "billing is not configured")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "unreadable body")
		return
	}
	if err := billing.VerifyWebhook(h.webhookSecret, r.Header, body, time.Now()); err != nil {
		h.logger.Warn().Err(err).Msg("billing: rejected webhook")
		writeError(w, http.StatusUnauthorized, "invalid signature")
		return
	}
	var ev billing.Event
	if err := json.Unmarshal(body, &ev); err != nil {
		writeError(w, http.StatusBadRequest, "invalid event")
		return
	}
	if err := h.events.HandleEvent(r.Context(), ev); err != nil {
		h.logger.Error().Err(err).Str("type", ev.Type).Msg("billing: webhook handling failed")
		writeError(w, http.StatusInternalServerError, "failed to apply event") // Dodo retries
		return
	}
	h.logger.Info().Str("type", ev.Type).Str("id", r.Header.Get("webhook-id")).Msg("billing: webhook applied")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// writeOutOfCredits is the shared 402 for metered endpoints.
func writeOutOfCredits(w http.ResponseWriter, err error) bool {
	if errors.Is(err, billing.ErrNoCredits) {
		writeError(w, http.StatusPaymentRequired, billing.ErrNoCredits.Error())
		return true
	}
	return false
}
