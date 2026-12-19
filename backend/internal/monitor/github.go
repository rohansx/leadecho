package monitor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leadecho/internal/database"
)

// sources: GitHub issues. Open issues that match a keyword ("alternative to
// X", "X doesn't support Y") are developers asking for what a product does.
// The search API allows 30 calls a minute with a token, 10 without; a 403 or
// 429 is logged and the keyword skipped until the next scan (no retry).

const (
	sourceSearchTimeout = 20 * time.Second
	sourceBodyRunes     = 2000
	sourceDefaultWindow = 7 * 24 * time.Hour
)

type githubSearchResult struct {
	Items []githubIssue `json:"items"`
}

type githubIssue struct {
	ID          int64           `json:"id"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	HTMLURL     string          `json:"html_url"`
	CreatedAt   time.Time       `json:"created_at"`
	Comments    int             `json:"comments"`
	PullRequest json.RawMessage `json:"pull_request"`
	User        struct {
		Login   string `json:"login"`
		HTMLURL string `json:"html_url"`
	} `json:"user"`
	Reactions struct {
		TotalCount int `json:"total_count"`
	} `json:"reactions"`
}

// sourceSince is the search window start: the scan's since, else a week.
func sourceSince(since time.Time) time.Time {
	if since.IsZero() {
		return time.Now().Add(-sourceDefaultWindow)
	}
	return since
}

// SearchGitHub finds open issues created since the cutoff that match term.
func (s *PublicSources) SearchGitHub(ctx context.Context, term string, since time.Time) ([]Post, error) {
	// ponytail: phrase-quoted so multi-word keywords match as written, like
	// the other sources; filterContent still applies the keyword's match type.
	q := fmt.Sprintf(`"%s" is:issue is:open created:>=%s`, strings.ReplaceAll(term, `"`, ""), sourceSince(since).UTC().Format("2006-01-02"))
	apiURL := fmt.Sprintf("%s/search/issues?q=%s&sort=created&order=desc&per_page=30", s.GitHubBase, url.QueryEscape(q))
	headers := map[string]string{"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
	if s.GitHubToken != "" {
		headers["Authorization"] = "Bearer " + s.GitHubToken
	}
	var result githubSearchResult
	if err := s.getJSONWith(ctx, apiURL, headers, &result); err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}
	return githubIssuePosts(result.Items), nil
}

// githubIssuePosts maps search items to posts, skipping pull requests.
func githubIssuePosts(items []githubIssue) []Post {
	posts := make([]Post, 0, len(items))
	for _, it := range items {
		if len(it.PullRequest) > 0 && string(it.PullRequest) != "null" {
			continue
		}
		content := it.Title
		if body := strings.TrimSpace(it.Body); body != "" {
			content = it.Title + "\n\n" + truncateRunes(body, sourceBodyRunes)
		}
		posts = append(posts, Post{
			Platform:   string(database.PlatformTypeGithub),
			ExternalID: "github_" + strconv.FormatInt(it.ID, 10),
			URL:        it.HTMLURL,
			Title:      it.Title,
			Content:    content,
			Author:     it.User.Login,
			AuthorURL:  it.User.HTMLURL,
			CreatedAt:  it.CreatedAt,
			Metadata:   map[string]any{"comments": it.Comments},
			Engagement: map[string]any{"comments": it.Comments, "reactions": it.Reactions.TotalCount},
		})
	}
	return posts
}

func (m *Monitor) crawlGitHub(ctx context.Context, wsID string, kw database.ListActiveKeywordsRow) []mentionAlert {
	sctx, cancel := context.WithTimeout(ctx, sourceSearchTimeout)
	defer cancel()
	posts, err := m.sources().SearchGitHub(sctx, kw.Term, sinceFrom(ctx))
	if err != nil {
		m.logger.Warn().Err(err).Str("keyword", kw.Term).Msg("github: search failed")
		return nil
	}
	alerts := m.insertPosts(ctx, wsID, kw, posts)
	if len(alerts) > 0 {
		m.logger.Info().Int("count", len(alerts)).Str("keyword", kw.Term).Msg("github: new mentions found")
	}
	return alerts
}
