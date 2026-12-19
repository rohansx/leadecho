package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const githubFixture = `{"total_count":3,"items":[
 {"id":101,"node_id":"I_a","title":"Alternative to Vanta for small teams?","body":"We need SOC2 evidence collection that is cheaper.","html_url":"https://github.com/o/r/issues/1","created_at":"2026-12-18T10:00:00Z","comments":4,"user":{"login":"alice","html_url":"https://github.com/alice"},"reactions":{"total_count":7}},
 {"id":102,"title":"Add Vanta export","body":"","html_url":"https://github.com/o/r/pull/2","created_at":"2026-12-18T11:00:00Z","comments":0,"user":{"login":"bob","html_url":"https://github.com/bob"},"pull_request":{"url":"https://api.github.com/repos/o/r/pulls/2"},"reactions":{"total_count":0}},
 {"id":103,"title":"Vanta integration is too expensive","body":null,"html_url":"https://github.com/o/r/issues/3","created_at":"2026-12-17T09:30:00Z","comments":1,"user":{"login":"carol","html_url":"https://github.com/carol"},"pull_request":null,"reactions":{"total_count":2}}
]}`

func TestGitHubIssuePosts(t *testing.T) {
	var res githubSearchResult
	if err := json.Unmarshal([]byte(githubFixture), &res); err != nil {
		t.Fatal(err)
	}
	posts := githubIssuePosts(res.Items)
	tests := []struct {
		id, author, authorURL, content string
		created                        time.Time
		reactions                      int
	}{
		{"github_101", "alice", "https://github.com/alice", "Alternative to Vanta for small teams?\n\nWe need SOC2 evidence collection that is cheaper.", time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC), 7},
		{"github_103", "carol", "https://github.com/carol", "Vanta integration is too expensive", time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC), 2},
	}
	if len(posts) != len(tests) {
		t.Fatalf("want %d posts (PR skipped), got %d: %+v", len(tests), len(posts), posts)
	}
	for i, tt := range tests {
		p := posts[i]
		if p.ExternalID != tt.id || p.Author != tt.author || p.AuthorURL != tt.authorURL || p.Content != tt.content ||
			!p.CreatedAt.Equal(tt.created) || p.Platform != "github" || p.Engagement["reactions"] != tt.reactions {
			t.Errorf("post %d = %+v", i, p)
		}
	}
}

func TestGitHubBodyTrimmed(t *testing.T) {
	posts := githubIssuePosts([]githubIssue{{ID: 1, Title: "t", Body: strings.Repeat("é", sourceBodyRunes+50)}})
	if got := len([]rune(posts[0].Content)); got != len("t\n\n")+sourceBodyRunes {
		t.Fatalf("content runes = %d", got)
	}
}

func TestSearchGitHubRequest(t *testing.T) {
	var gotQ, gotAuth, gotVer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQ, gotAuth, gotVer = r.URL.Query().Get("q"), r.Header.Get("Authorization"), r.Header.Get("X-GitHub-Api-Version")
		fmt.Fprint(w, githubFixture)
	}))
	defer srv.Close()
	src := &PublicSources{Client: srv.Client(), GitHubBase: srv.URL, GitHubToken: "tok"}
	since := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	posts, err := src.SearchGitHub(context.Background(), "vanta alternative", since)
	if err != nil || len(posts) != 2 {
		t.Fatalf("posts=%d err=%v", len(posts), err)
	}
	if gotQ != `"vanta alternative" is:issue is:open created:>=2026-12-12` || gotAuth != "Bearer tok" || gotVer != "2022-11-28" {
		t.Fatalf("q=%q auth=%q ver=%q", gotQ, gotAuth, gotVer)
	}
}

const seFixture = `{"items":[
 {"question_id":7901,"title":"Cheaper alternative to Datadog for &quot;small&quot; teams?","body":"<p>We pay too much for <code>Datadog</code>.</p>\n<p>Any &amp; all ideas?</p>","link":"https://stackoverflow.com/questions/7901/cheaper","creation_date":1766052000,"score":3,"answer_count":1,"owner":{"display_name":"dev_dan","link":"https://stackoverflow.com/users/1/dev-dan"}},
 {"question_id":7902,"title":"Grafana vs Datadog","body":"","link":"https://stackoverflow.com/questions/7902/x","creation_date":1766055600,"score":0,"answer_count":0,"owner":{"display_name":"ann"}}
],"has_more":false,"quota_max":300,"quota_remaining":287}`

func TestSEPosts(t *testing.T) {
	var res seSearchResult
	if err := json.Unmarshal([]byte(seFixture), &res); err != nil {
		t.Fatal(err)
	}
	posts := sePosts(res.Items, "stackoverflow")
	tests := []struct {
		id, author, content string
		created             int64
	}{
		{"stackexchange_stackoverflow_7901", "dev_dan", "Cheaper alternative to Datadog for &quot;small&quot; teams?\n\nWe pay too much for Datadog.\n\n\nAny & all ideas?", 1766052000},
		{"stackexchange_stackoverflow_7902", "ann", "Grafana vs Datadog", 1766055600},
	}
	if len(posts) != len(tests) {
		t.Fatalf("got %d posts", len(posts))
	}
	for i, tt := range tests {
		p := posts[i]
		if p.ExternalID != tt.id || p.Author != tt.author || p.Content != tt.content || p.CreatedAt.Unix() != tt.created || p.Platform != "stackexchange" {
			t.Errorf("post %d = %q / %q / %q / %d", i, p.ExternalID, p.Author, p.Content, p.CreatedAt.Unix())
		}
	}
}

func TestSENextAllowed(t *testing.T) {
	now := time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC)
	zero, some := 0, 5
	tests := []struct {
		name string
		r    seSearchResult
		want time.Time
	}{
		{"no backoff", seSearchResult{QuotaRemaining: &some}, now},
		{"backoff", seSearchResult{Backoff: 10, QuotaRemaining: &some}, now.Add(10 * time.Second)},
		{"quota spent", seSearchResult{QuotaRemaining: &zero}, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		if got := seNextAllowed(tt.r, now); !got.Equal(tt.want) {
			t.Errorf("%s: got %v want %v", tt.name, got, tt.want)
		}
	}
}

func TestSearchStackExchangeBackoff(t *testing.T) {
	t.Cleanup(func() { seBackoffUntil.Store(0) })
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("key") != "k" || r.URL.Query().Get("site") != "stackoverflow" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"items":[],"backoff":60,"quota_remaining":200}`)
	}))
	defer srv.Close()
	src := &PublicSources{Client: srv.Client(), StackExchangeBase: srv.URL, StackExchangeKey: "k"}
	for i := 0; i < 2; i++ {
		if _, err := src.SearchStackExchange(context.Background(), "datadog", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("backoff not honoured: %d calls", calls)
	}
}
