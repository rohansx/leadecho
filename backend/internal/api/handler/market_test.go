package handler

import (
	"testing"
	"time"

	"leadecho/internal/database"
)

func TestGroupMarket(t *testing.T) {
	at := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }
	posts := []database.MarketPost{ // newest first, as the query returns them
		{MentionID: "1", Kind: "news", Name: "Groww: refund ruling", Platform: "twitter", At: at(30)},
		{MentionID: "2", Kind: "competitor", Name: "Enrichwise", Platform: "linkedin", At: at(29)},
		{MentionID: "3", Kind: "news", Name: "groww: Refund Ruling ", Platform: "linkedin", At: at(28)},
		{MentionID: "4", Kind: "news", Name: "SEBI new MF rule", Platform: "twitter", At: at(27)},
		{MentionID: "5", Kind: "news", Name: "Groww: refund ruling", Platform: "twitter", At: at(26)},
		{MentionID: "6", Kind: "competitor", Name: "PrimeInvestor", Platform: "twitter", At: at(25)},
		{MentionID: "7", Kind: "competitor", Name: "enrichwise", Platform: "twitter", At: at(24)},
		{MentionID: "8", Kind: "news", Name: "", Platform: "twitter", At: at(23)},
	}

	stories := groupMarket(posts, "news", 2, 2)
	if len(stories) != 1 {
		t.Fatalf("stories = %d, want 1 (a single post is not a shared story)", len(stories))
	}
	s := stories[0]
	if s.Name != "Groww: refund ruling" || s.Count != 3 || len(s.Posts) != 2 || s.Posts[0].MentionID != "1" {
		t.Errorf("story = %+v", s)
	}
	if !s.FirstAt.Equal(at(26)) || !s.LastAt.Equal(at(30)) || len(s.Platforms) != 2 {
		t.Errorf("story span/platforms = %v %v %v", s.FirstAt, s.LastAt, s.Platforms)
	}

	comps := groupMarket(posts, "competitor", 1, 3)
	if len(comps) != 2 || comps[0].Name != "Enrichwise" || comps[0].Count != 2 || comps[1].Name != "PrimeInvestor" {
		t.Errorf("competitors = %+v", comps)
	}

	if got := groupMarket(nil, "news", 2, 5); got == nil || len(got) != 0 {
		t.Errorf("empty input must give an empty (non-nil) list, got %v", got)
	}
}
