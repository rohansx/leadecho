package monitor

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	"leadecho/internal/database"
)

// sources: Stack Exchange questions (Stack Overflow). Anonymous use allows
// 300 requests a day per IP; STACKEXCHANGE_KEY raises it to 10,000. The API
// asks clients to honour "backoff" (seconds) and stop at quota_remaining 0.

const stackExchangeSite = "stackoverflow"

// seBackoffUntil (unix seconds) pauses every Stack Exchange call until then.
// Process-wide because the quota is per IP/key, not per workspace.
var seBackoffUntil atomic.Int64

type seSearchResult struct {
	Items          []seQuestion `json:"items"`
	Backoff        int          `json:"backoff"`
	QuotaRemaining *int         `json:"quota_remaining"`
}

type seQuestion struct {
	QuestionID   int64  `json:"question_id"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	Link         string `json:"link"`
	CreationDate int64  `json:"creation_date"`
	Score        int    `json:"score"`
	AnswerCount  int    `json:"answer_count"`
	Owner        struct {
		DisplayName string `json:"display_name"`
		Link        string `json:"link"`
	} `json:"owner"`
}

// SearchStackExchange finds questions created since the cutoff that match
// term. Returns no posts (and makes no call) while backing off.
func (s *PublicSources) SearchStackExchange(ctx context.Context, term string, since time.Time) ([]Post, error) {
	if time.Now().Unix() < seBackoffUntil.Load() {
		return nil, nil
	}
	apiURL := fmt.Sprintf("%s/2.3/search/advanced?order=desc&sort=creation&q=%s&site=%s&fromdate=%d&pagesize=30&filter=withbody",
		s.StackExchangeBase, url.QueryEscape(term), stackExchangeSite, sourceSince(since).Unix())
	if s.StackExchangeKey != "" {
		apiURL += "&key=" + url.QueryEscape(s.StackExchangeKey)
	}
	var result seSearchResult
	if err := s.getJSON(ctx, apiURL, &result); err != nil {
		return nil, fmt.Errorf("stackexchange: %w", err)
	}
	seBackoffUntil.Store(seNextAllowed(result, time.Now()).Unix())
	return sePosts(result.Items, stackExchangeSite), nil
}

// seNextAllowed is when the next call may go out: after the requested
// backoff, or at the next UTC midnight (quota reset) once the quota is spent.
func seNextAllowed(r seSearchResult, now time.Time) time.Time {
	if r.QuotaRemaining != nil && *r.QuotaRemaining <= 0 {
		y, mo, d := now.UTC().Date()
		return time.Date(y, mo, d+1, 0, 0, 0, 0, time.UTC)
	}
	return now.Add(time.Duration(r.Backoff) * time.Second)
}

func sePosts(items []seQuestion, site string) []Post {
	posts := make([]Post, 0, len(items))
	for _, q := range items {
		content := q.Title
		if body := cleanHNText(q.Body); body != "" {
			content = q.Title + "\n\n" + truncateRunes(body, sourceBodyRunes)
		}
		posts = append(posts, Post{
			Platform:   string(database.PlatformTypeStackexchange),
			ExternalID: "stackexchange_" + site + "_" + strconv.FormatInt(q.QuestionID, 10),
			URL:        q.Link,
			Title:      q.Title,
			Content:    content,
			Author:     q.Owner.DisplayName,
			AuthorURL:  q.Owner.Link,
			CreatedAt:  time.Unix(q.CreationDate, 0),
			Metadata:   map[string]any{"site": site, "score": q.Score},
			Engagement: map[string]any{"score": q.Score, "answer_count": q.AnswerCount},
		})
	}
	return posts
}

func (m *Monitor) crawlStackExchange(ctx context.Context, wsID string, kw database.ListActiveKeywordsRow) []mentionAlert {
	sctx, cancel := context.WithTimeout(ctx, sourceSearchTimeout)
	defer cancel()
	posts, err := m.sources().SearchStackExchange(sctx, kw.Term, sinceFrom(ctx))
	if err != nil {
		m.logger.Warn().Err(err).Str("keyword", kw.Term).Msg("stackexchange: search failed")
		return nil
	}
	alerts := m.insertPosts(ctx, wsID, kw, posts)
	if len(alerts) > 0 {
		m.logger.Info().Int("count", len(alerts)).Str("keyword", kw.Term).Msg("stackexchange: new mentions found")
	}
	return alerts
}
