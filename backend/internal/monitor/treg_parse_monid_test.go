package monitor

import "testing"

// A Monid free Reddit answer (served in place of anyapi.reddit.search) must
// parse like anyapi's: same id (so "reddit_<id>" dedupes), author, time.
func TestParseMonidRedditPosts(t *testing.T) {
	body := []byte(`{"output":{"posts":[{"id":"1ygc0dc","url":"https://www.reddit.com/r/ProductivityApps/comments/1ygc0dc/x/",
		"author":{"handle":"supportingthedogs"},"title":"Granola alternative?","subreddit":"ProductivityApps",
		"text":"Looking for a Mac notetaker","likes":82,"comments":52,"postedAt":"2026-12-08T23:53:22.000Z"}]}}`)
	ps := parseTregPosts(body)
	if len(ps) != 1 {
		t.Fatalf("posts = %d", len(ps))
	}
	p := ps[0]
	if p.ID != "1ygc0dc" || p.Author != "supportingthedogs" || p.Subreddit != "ProductivityApps" || p.Likes != 82 || p.Replies != 52 || p.CreatedAt.IsZero() {
		t.Fatalf("parsed %+v", p)
	}
}
