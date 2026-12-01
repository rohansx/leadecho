package monitor

import "testing"

// A workspace with profiles but no embedded pain points (onboarded before an
// embedding key was set, or an embed call failed) must not drop every post
// as "low similarity": there is nothing to compare against.
func TestLowPainPointSimilarity(t *testing.T) {
	cases := []struct {
		name    string
		matches int
		best    float64
		want    bool
	}{
		{"no embedded pain points: classify everything", 0, 0, false},
		{"embedded, close match: keep", 3, 0.62, false},
		{"embedded, at threshold: keep", 3, 0.40, false},
		{"embedded, far: skip", 3, 0.21, true},
		// Real "how do I get my first customers" leads measured 0.31-0.398
		// against short pain-point labels (dogfood audit, 2026-11-28).
		{"first-customers ask at 0.32: keep", 3, 0.32, false},
		{"just under the floor: skip", 3, 0.29, true},
	}
	for _, c := range cases {
		if got := lowPainPointSimilarity(c.matches, c.best); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestScoreStage1Rules(t *testing.T) {
	tests := []struct {
		name    string
		title   string
		content string
		want    bool
	}{
		{"too short", "", "short", false},
		{"short title, no body", "lol", "", false},
		{"spam pattern", "", "Click here to win a prize! " + string(make([]byte, 50)), false},
		{"valid post", "", "We are a 10-person team looking for a CRM that integrates with Reddit monitoring. Budget is around $100/mo.", true},
		// Real posts the old 50-character body check dropped unread.
		{"question in the title, empty body", "Anyone switched from Plaud to Wispr Flow?", "", true},
		{"short question, no title", "", "Does anyone use dictation on a Mac?", true},
		// X Articles arrive as the bare link: nothing to judge (27% of one workspace's X posts).
		{"bare link only", "", "https://x.com/i/article/2127470099456004096", false},
		{"bare link, padded", " ", "  https://x.com/i/article/2127470099456004096\n", false},
		{"link with words", "", "Is this a good fund? https://x.com/i/article/2127470099456004096", true},
		{"link post with a title", "Which mutual fund for my goals?", "https://example.com/post", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scoreStage1Rules(tt.title, tt.content); got != tt.want {
				t.Errorf("scoreStage1Rules() = %v, want %v", got, tt.want)
			}
		})
	}
}
