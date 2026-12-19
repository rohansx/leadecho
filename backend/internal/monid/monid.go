// Package monid answers treg's people tools from Monid's free tier
// (provider "sft": 30 calls a day per tool, 300 a day across all of them,
// per Monid workspace). It plugs into treg.Client as its FreeFirst source:
// a hit is free, anything else (miss, rate limit, error) falls back to treg.
package monid

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"leadecho/internal/treg"
)

const (
	DefaultBaseURL = "https://api.monid.ai"
	provider       = "sft"
	pollEvery      = 3 * time.Second
	maxBodyBytes   = 4 << 20
)

// Client calls POST /v1/run. A nil *Client is valid and handles nothing.
type Client struct {
	key, base string
	http      *http.Client
	logger    zerolog.Logger
	pausedTil sync.Map // endpoint -> time.Time
	now       func() time.Time
	mu        sync.Mutex
	used      map[string]int // endpoint -> calls today (routes with a daily cap)
	usedDay   string
}

// take counts one call against a route's daily cap. ponytail: in memory, so
// a restart or a second replica resets it; Monid's own 429 still stops us.
func (c *Client) take(endpoint string, daily int) bool {
	if daily <= 0 {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if day := c.now().UTC().Format(time.DateOnly); day != c.usedDay || c.used == nil {
		c.used, c.usedDay = map[string]int{}, day
	}
	if c.used[endpoint] >= daily {
		return false
	}
	c.used[endpoint]++
	return true
}

// New returns nil when no key is set.
func New(key, baseURL string, logger zerolog.Logger) *Client {
	if key == "" {
		return nil
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{key: key, base: strings.TrimRight(baseURL, "/"),
		http: &http.Client{Timeout: 100 * time.Second}, logger: logger, now: time.Now}
}

// route maps one treg tool to a Monid endpoint: in builds the Monid body
// from treg's (nil: can't serve this request) and out reshapes Monid's
// output into what treg's callers parse (nil: no answer).
type route struct {
	endpoint string
	in       func(map[string]any) map[string]any
	out      func(out any, in map[string]any) map[string]any
	// budget bounds one attempt (run plus polling), leaving the caller's
	// deadline time for treg. An email miss can take Monid about a minute.
	budget time.Duration
	// daily caps this route's calls per UTC day (0 = Monid's own limits only),
	// so a cheap, frequent tool can't use up the 300 shared free calls.
	daily int
}

// ponytail: input field names follow Monid's endpoint summaries ("url",
// "firstName", "lastName", "companyDomain", "description"). Confirm them
// with POST /v1/inspect once a key exists.
var routes = map[string]route{
	"treg.people.enrich":     {"/free/linkedin/enrich", linkedInIn, profileOut, 20 * time.Second, 0},
	"treg.people.email.find": {"/free/people/enrich", emailIn, emailOut, 25 * time.Second, 0},
	"treg.people.search":     {"/free/people/search-by-description", searchIn, searchOut, 60 * time.Second, 0},
	// Reddit saves ~$0.0004 a search, people lookups $0.001-0.007: keep half
	// the shared 300 for them.
	"anyapi.reddit.search": {"/free/reddit/search", redditIn, redditOut, 20 * time.Second, 150},
}

func (c *Client) Handles(tool string) bool {
	_, ok := routes[tool]
	return c != nil && ok
}

// Try implements treg.FreeFirst.
func (c *Client) Try(ctx context.Context, req treg.Request) (*treg.Response, string, string) {
	r, ok := routes[req.Tool]
	if c == nil || !ok {
		return nil, "", ""
	}
	body := r.in(asMap(req.Body))
	if body == nil {
		return nil, "", ""
	}
	if until, ok := c.pausedTil.Load(r.endpoint); ok && c.now().Before(until.(time.Time)) {
		return nil, "", "" // rate limited: no call made
	}
	if !c.take(r.endpoint, r.daily) {
		return nil, "", "" // this route's share of today's free calls is used
	}
	tool := "monid" + strings.ReplaceAll(r.endpoint, "/", ".")
	rctx, cancel := context.WithTimeout(ctx, r.budget)
	defer cancel()
	runID, output, status := c.run(rctx, r.endpoint, body)
	if status != "ok" {
		return nil, tool, status
	}
	mapped := r.out(output, body)
	if mapped == nil {
		return nil, tool, "miss"
	}
	b, err := json.Marshal(map[string]any{"output": mapped})
	if err != nil {
		return nil, tool, "encode_error"
	}
	return &treg.Response{Status: http.StatusOK, Body: b, CallID: runID, ServedBy: treg.FreeServedBy}, tool, "ok"
}

type runResult struct {
	RunID            string          `json:"runId"`
	Status           string          `json:"status"`
	Output           json.RawMessage `json:"output"`
	ProviderResponse struct {
		HTTPStatus int `json:"httpStatus"`
	} `json:"providerResponse"`
	ErrorCode string `json:"errorCode"`
}

// run makes one free run (maxCost 0: Monid refuses rather than charges).
// status is "ok" with output, or a short reason for the ledger.
func (c *Client) run(ctx context.Context, endpoint string, body map[string]any) (string, any, string) {
	payload, _ := json.Marshal(map[string]any{
		"provider": provider, "endpoint": endpoint, "maxCost": 0,
		"input": map[string]any{"body": body}, "tag": "leadecho",
	})
	res, code, hdr, err := c.do(ctx, http.MethodPost, "/v1/run", payload)
	if err != nil {
		return "", nil, "error"
	}
	if code == http.StatusAccepted {
		if res.RunID == "" {
			return "", nil, "no_run_id"
		}
		res, code, hdr, err = c.poll(ctx, res.RunID)
		if err != nil {
			return res.RunID, nil, "timeout"
		}
	}
	switch code {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		c.pause(endpoint, retryAfter(hdr, time.Minute))
		return "", nil, "rate_limited"
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusPaymentRequired:
		c.pause(endpoint, 10*time.Minute) // bad key or no access: don't pay a round trip per call
		return "", nil, "http_" + strconv.Itoa(code)
	case http.StatusBadRequest:
		if quotaGone(res.ErrorCode) {
			c.pause(endpoint, untilMidnight(c.now()))
		}
		return "", nil, strings.ToLower(firstNonEmpty(res.ErrorCode, "http_400"))
	case http.StatusNotFound:
		return res.RunID, nil, "miss"
	default:
		return res.RunID, nil, "http_" + strconv.Itoa(code)
	}
	if res.Status != "COMPLETED" {
		if res.Status == "BLOCKED" {
			c.pause(endpoint, untilMidnight(c.now()))
		}
		return res.RunID, nil, strings.ToLower(firstNonEmpty(res.Status, "unknown"))
	}
	if s := res.ProviderResponse.HTTPStatus; s != 0 && (s < 200 || s > 299) {
		return res.RunID, nil, "miss" // e.g. 404: no email / no such person
	}
	var out any
	if len(res.Output) == 0 || json.Unmarshal(res.Output, &out) != nil || out == nil {
		return res.RunID, nil, "miss"
	}
	return res.RunID, out, "ok"
}

// quotaGone: Monid would have to charge (maxCost 0), so today's free calls are used.
func quotaGone(code string) bool {
	return code == "MAX_COST_EXCEEDED" || code == "FREE_LOOKUPS_USED"
}

// poll waits for an async run; ctx (the route budget) bounds it.
func (c *Client) poll(ctx context.Context, runID string) (runResult, int, http.Header, error) {
	for {
		select {
		case <-ctx.Done():
			return runResult{RunID: runID}, 0, nil, ctx.Err()
		case <-time.After(pollEvery):
		}
		res, code, hdr, err := c.do(ctx, http.MethodGet, "/v1/runs/"+url.PathEscape(runID), nil)
		if err != nil {
			return runResult{RunID: runID}, 0, nil, err
		}
		if code == http.StatusOK {
			switch res.Status {
			case "READY", "RUNNING", "STOPPING":
				continue
			}
		}
		res.RunID = firstNonEmpty(res.RunID, runID)
		return res, code, hdr, nil
	}
}

func (c *Client) do(ctx context.Context, method, path string, payload []byte) (runResult, int, http.Header, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return runResult{}, 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		c.logger.Debug().Err(err).Str("path", path).Msg("monid: request failed")
		return runResult{}, 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return runResult{}, resp.StatusCode, resp.Header, err
	}
	var res runResult
	_ = json.Unmarshal(raw, &res) // error bodies carry errorCode; others may not parse
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.logger.Error().Str("alert", "monid").Int("status", resp.StatusCode).Msg("monid: key refused; treg serves people lookups meanwhile")
	}
	return res, resp.StatusCode, resp.Header, nil
}

func (c *Client) pause(endpoint string, d time.Duration) {
	c.pausedTil.Store(endpoint, c.now().Add(d))
}

func retryAfter(h http.Header, def time.Duration) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return def
}

func untilMidnight(now time.Time) time.Duration {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Sub(now)
}

// ---- treg body -> Monid body ------------------------------------------------

func linkedInURL(b map[string]any) string {
	if u := str(b, "linkedin_url"); strings.Contains(strings.ToLower(u), "linkedin.com/in/") {
		return u
	}
	if h := str(b, "linkedin_handle"); h != "" && !strings.ContainsAny(h, "/?# ") {
		return "https://www.linkedin.com/in/" + h
	}
	return ""
}

func linkedInIn(b map[string]any) map[string]any {
	if u := linkedInURL(b); u != "" {
		return map[string]any{"url": u}
	}
	return nil // treg's email lookup: Monid's profile tool takes only a link
}

func emailIn(b map[string]any) map[string]any {
	if u := linkedInURL(b); u != "" {
		return map[string]any{"url": u}
	}
	first, last, ok := strings.Cut(str(b, "full_name"), " ")
	if domain := str(b, "domain"); ok && domain != "" {
		return map[string]any{"firstName": first, "lastName": strings.TrimSpace(last), "companyDomain": domain}
	}
	return nil
}

func searchIn(b map[string]any) map[string]any {
	if q := str(b, "q"); q != "" {
		return map[string]any{"description": q}
	}
	return nil
}

// redditIn maps anyapi's {query, sort, timeframe} to Monid's search.
func redditIn(b map[string]any) map[string]any {
	q := str(b, "query")
	if q == "" {
		return nil
	}
	within := map[string]string{"hour": "yesterday", "day": "yesterday", "week": "this-week", "month": "this-month", "year": "this-year", "all": "all-time"}[str(b, "timeframe")]
	sort := str(b, "sort")
	if sort != "relevance" && sort != "new" && sort != "top" && sort != "comments" {
		sort = "relevance"
	}
	return map[string]any{"query": q, "sort": sort, "postedWithin": firstNonEmpty(within, "this-week"), "limit": 25}
}

// ---- Monid output -> treg output ---------------------------------------------

// redditOut passes Monid's posts through: the monitor's generic row parser
// reads id, url, title, subreddit, author.handle, text, likes, comments, postedAt.
func redditOut(o any, _ map[string]any) map[string]any {
	m, _ := o.(map[string]any)
	if posts, ok := m["posts"].([]any); ok && len(posts) > 0 {
		return map[string]any{"posts": posts}
	}
	return nil
}

func profileOut(o any, in map[string]any) map[string]any {
	m, _ := o.(map[string]any)
	if str(m, "name") == "" {
		return nil
	}
	return map[string]any{
		"full_name": str(m, "name"), "title": str(m, "title"), "company": str(m, "company"),
		"location":     str(m, "location"),
		"linkedin_url": firstNonEmpty(str(m, "linkedinUrl"), str(in, "url")), // the email step looks it up by this
	}
}

func emailOut(o any, _ map[string]any) map[string]any {
	m, _ := o.(map[string]any)
	if str(m, "email") == "" {
		return nil
	}
	out := map[string]any{"email": str(m, "email")}
	if emp, ok := m["employer"].(map[string]any); ok {
		out["company"], out["company_domain"] = str(emp, "name"), str(emp, "domain")
	}
	return out
}

// searchOut keeps the answer only when someone works at the company the
// query names ("<titles> at <company>"): callers drop people elsewhere, and
// an answer with nobody left would stop treg from searching.
func searchOut(o any, in map[string]any) map[string]any {
	list, _ := o.([]any)
	if m, ok := o.(map[string]any); ok { // {people: [...]} or {results: [...]}
		for _, k := range []string{"people", "results", "items", "data"} {
			if l, ok := m[k].([]any); ok {
				list = l
				break
			}
		}
	}
	people := make([]map[string]any, 0, len(list))
	for _, p := range list {
		m, _ := p.(map[string]any)
		if str(m, "name") == "" {
			continue
		}
		people = append(people, map[string]any{
			"name": str(m, "name"), "title": str(m, "title"), "company": str(m, "company"),
			"location": str(m, "location"), "profile_url": str(m, "linkedinUrl"),
		})
	}
	if len(people) == 0 || !anyAt(people, queryCompany(str(in, "description"))) {
		return nil
	}
	return map[string]any{"people": people}
}

func queryCompany(q string) string {
	if i := strings.LastIndex(strings.ToLower(q), " at "); i >= 0 {
		return strings.ToLower(strings.TrimSpace(q[i+4:]))
	}
	return ""
}

func anyAt(people []map[string]any, company string) bool {
	if company == "" {
		return true
	}
	for _, p := range people {
		c := strings.ToLower(p["company"].(string))
		if c != "" && (strings.Contains(c, company) || strings.Contains(company, c)) {
			return true
		}
	}
	return false
}

// ---- helpers -------------------------------------------------------------------

func asMap(v any) map[string]any {
	switch b := v.(type) {
	case map[string]any:
		return b
	case map[string]string:
		m := make(map[string]any, len(b))
		for k, s := range b {
			m[k] = s
		}
		return m
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

var _ treg.FreeFirst = (*Client)(nil)

// String hides the key from %v.
func (c *Client) String() string { return fmt.Sprintf("monid.Client{%s}", c.base) }
