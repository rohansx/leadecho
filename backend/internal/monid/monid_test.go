package monid

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/rs/zerolog"

	"leadecho/internal/database"
	"leadecho/internal/treg"
)

type ledger struct {
	rows []database.RecordTregCallParams
}

func (l *ledger) RecordTregCall(_ context.Context, a database.RecordTregCallParams) error {
	l.rows = append(l.rows, a)
	return nil
}

const ws = "11111111-1111-1111-1111-111111111111"

// One fake Monid and one fake treg: Monid answers the email lookup and
// the people search, misses the profile, and rate-limits once; treg answers
// whatever Monid did not.
func TestFreeFirstThenTreg(t *testing.T) {
	var monidCalls, tregCalls atomic.Int32
	mon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		monidCalls.Add(1)
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("auth header %q", r.Header.Get("Authorization"))
		}
		var req struct {
			Provider, Endpoint string
			MaxCost            *float64
			Input              struct{ Body map[string]any }
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Provider != "sft" || req.MaxCost == nil || *req.MaxCost != 0 {
			t.Errorf("run must be sft with maxCost 0: %+v", req)
		}
		switch req.Endpoint {
		case "/free/people/enrich":
			if req.Input.Body["url"] != "https://www.linkedin.com/in/jane" {
				t.Errorf("email lookup body %v", req.Input.Body)
			}
			io.WriteString(w, `{"runId":"r1","status":"COMPLETED","providerResponse":{"httpStatus":200},
				"output":{"email":"jane@acme.com","verified":true,"employer":{"name":"Acme","domain":"acme.com"}}}`)
		case "/free/people/search-by-description":
			io.WriteString(w, `{"runId":"r2","status":"COMPLETED","output":{"people":[
				{"name":"Bob Lee","title":"CTO","company":"Acme","location":"SF","linkedinUrl":"https://www.linkedin.com/in/bob"}]}}`)
		case "/free/linkedin/enrich":
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, `{"code":429,"errorCode":"RATE_LIMITED"}`)
		}
	}))
	defer mon.Close()
	tr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tregCalls.Add(1)
		w.Header().Set("X-Treg-Cost-Micro", "1000")
		io.WriteString(w, `{"output":{"full_name":"Jane Doe","company":"Acme"}}`)
	}))
	defer tr.Close()

	led := &ledger{}
	tc := treg.New(treg.Config{Token: "t", OrgID: "o", BaseURL: tr.URL}, led, zerolog.Nop())
	tc.SetFreeFirst(New("k", mon.URL, zerolog.Nop()))
	ctx := context.Background()
	call := func(tool string, body any) map[string]any {
		t.Helper()
		resp, err := tc.Call(ctx, treg.Request{WorkspaceID: ws, Tool: tool, Body: body})
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		var v struct{ Output map[string]any }
		_ = json.Unmarshal(resp.Body, &v)
		return v.Output
	}

	// Email: Monid hit, treg not called, nothing billed.
	if out := call("treg.people.email.find", map[string]any{"linkedin_url": "https://www.linkedin.com/in/jane"}); out["email"] != "jane@acme.com" {
		t.Fatalf("email out %v", out)
	}
	if tregCalls.Load() != 0 {
		t.Fatalf("treg called on a Monid hit")
	}
	// People search: reshaped into treg's {people:[{name,profile_url}]}.
	out := call("treg.people.search", map[string]string{"q": "CTO at Acme"})
	people, _ := out["people"].([]any)
	if len(people) != 1 || people[0].(map[string]any)["profile_url"] != "https://www.linkedin.com/in/bob" {
		t.Fatalf("search out %v", out)
	}
	// Profile: Monid rate-limited -> treg answers.
	if out := call("treg.people.enrich", map[string]any{"linkedin_url": "https://www.linkedin.com/in/jane"}); out["full_name"] != "Jane Doe" {
		t.Fatalf("profile fallback out %v", out)
	}
	// Paused after the 429: the next profile lookup goes straight to treg.
	before := monidCalls.Load()
	call("treg.people.enrich", map[string]any{"linkedin_url": "https://www.linkedin.com/in/kim"})
	if monidCalls.Load() != before {
		t.Fatalf("monid called while paused")
	}
	// Tools Monid doesn't serve never reach it.
	call("treg.companies.enrich", map[string]any{"domain": "acme.com"})
	if monidCalls.Load() != before {
		t.Fatalf("monid called for an unsupported tool")
	}
	if tregCalls.Load() != 3 {
		t.Fatalf("treg calls = %d, want 3", tregCalls.Load())
	}
	// Ledger: free calls are recorded under their own tool name.
	got := map[string]string{}
	for _, r := range led.rows {
		got[r.Tool] = r.Status
	}
	if got["monid.free.people.enrich"] != "ok" || got["monid.free.linkedin.enrich"] != "rate_limited" {
		t.Fatalf("ledger %v", got)
	}
}

func TestBodies(t *testing.T) {
	if b := emailIn(map[string]any{"domain": "acme.com", "full_name": "Jane van Doe"}); b["firstName"] != "Jane" || b["lastName"] != "van Doe" {
		t.Fatalf("name split %v", b)
	}
	if emailIn(map[string]any{"domain": "acme.com", "full_name": "Jane"}) != nil {
		t.Fatal("single name must not be sent")
	}
	if linkedInIn(map[string]any{"email": "a@b.c"}) != nil {
		t.Fatal("email-only profile lookup is treg's")
	}
	if b := linkedInIn(map[string]any{"linkedin_handle": "jane-doe"}); b["url"] != "https://www.linkedin.com/in/jane-doe" {
		t.Fatalf("handle %v", b)
	}
	// Search: people only at other companies is a miss, so treg still searches.
	other := map[string]any{"people": []any{map[string]any{"name": "Al", "company": "Globex"}}}
	if searchOut(other, map[string]any{"description": "CTO at Acme"}) != nil {
		t.Fatal("nobody at Acme must be a miss")
	}
	if searchOut(other, map[string]any{"description": "CTO at Globex Corp"}) == nil {
		t.Fatal("Globex matches Globex Corp")
	}
	// Profile without linkedinUrl keeps the requested link.
	if o := profileOut(map[string]any{"name": "Jane"}, map[string]any{"url": "https://www.linkedin.com/in/jane"}); o["linkedin_url"] != "https://www.linkedin.com/in/jane" {
		t.Fatalf("profile link %v", o)
	}
	var nilClient *Client
	if nilClient.Handles("treg.people.enrich") {
		t.Fatal("nil client handles nothing")
	}
}

// A 400 that is not about the free quota (bad input) must not switch the
// endpoint off for the day; MAX_COST_EXCEEDED must.
func TestPauseOnlyWhenQuotaGone(t *testing.T) {
	code := "VALIDATION_FAILED"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"code":400,"errorCode":"`+code+`"}`)
	}))
	defer srv.Close()
	c := New("k", srv.URL, zerolog.Nop())
	req := treg.Request{WorkspaceID: ws, Tool: "treg.people.enrich", Body: map[string]any{"linkedin_url": "https://www.linkedin.com/in/x"}}
	if _, tool, st := c.Try(context.Background(), req); tool == "" || st != "validation_failed" {
		t.Fatalf("first: %q %q", tool, st)
	}
	if _, tool, _ := c.Try(context.Background(), req); tool == "" {
		t.Fatal("bad input paused the endpoint")
	}
	code = "MAX_COST_EXCEEDED"
	c.Try(context.Background(), req)
	if _, tool, _ := c.Try(context.Background(), req); tool != "" {
		t.Fatal("quota gone: endpoint should be paused")
	}
}

func TestRedditRoute(t *testing.T) {
	b := redditIn(map[string]any{"query": `"granola"`, "sort": "relevance", "timeframe": "week"})
	if b["postedWithin"] != "this-week" || b["sort"] != "relevance" || b["limit"] != 25 {
		t.Fatalf("reddit body %v", b)
	}
	if redditOut(map[string]any{"query": "x", "posts": []any{}}, nil) != nil {
		t.Fatal("no posts must be a miss")
	}
	c := New("k", "http://127.0.0.1:1", zerolog.Nop())
	for i := 0; i < 150; i++ {
		if !c.take("/free/reddit/search", 150) {
			t.Fatalf("cap hit early at %d", i)
		}
	}
	if c.take("/free/reddit/search", 150) {
		t.Fatal("151st call allowed")
	}
	if !c.take("/free/people/enrich", 0) {
		t.Fatal("uncapped route refused")
	}
}
