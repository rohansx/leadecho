package monitor

import "testing"

// Dogfood audit 2026-11-28: HN search matched loose words ("Ask HN how to
// get users" returned launches, 87k hits unquoted vs 72 as a phrase) and
// Dev.to searched the tag "marketing" for "marketing on reddit without
// getting banned" (316 of 352 posts, 0 leads).

func TestHNQueryIsAPhrase(t *testing.T) {
	cases := map[string]string{
		"how to get users":       `"how to get users"`,
		"Syften":                 "Syften",
		`"exact" already quoted`: `"exact" already quoted`,
		"  two words ":           `"two words"`,
	}
	for in, want := range cases {
		if got := hnQuery(in); got != want {
			t.Errorf("hnQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHNLaunchStoriesAreSkipped(t *testing.T) {
	for _, title := range []string{"Show HN: My app", "Launch HN: Acme (YC W26)", "show hn: lower"} {
		if _, ok := hnHitPost(hnHit{ObjectID: "1", Title: title, StoryText: "we built a thing"}); ok {
			t.Errorf("%q kept: a launch is never someone asking", title)
		}
	}
	if _, ok := hnHitPost(hnHit{ObjectID: "2", Title: "Ask HN: How do you find first users?"}); !ok {
		t.Error("an Ask HN story was dropped")
	}
	if _, ok := hnHitPost(hnHit{ObjectID: "3", CommentText: "We struggle to find our first users"}); !ok {
		t.Error("a comment (no title) was dropped")
	}
}

func TestDevToTagIsTheSpecificWord(t *testing.T) {
	cases := map[string]string{
		"marketing on reddit without getting banned": "reddit",
		"reddit keyword alerts tool":                 "reddit",
		"how to find customers":                      "find", // only generic words: first usable one, as before
		"Syften alternative":                         "syften",
		"analytics slowing down postgres":            "postgres",
		"cdc without kafka":                          "cdc",
	}
	for in, want := range cases {
		if got := devtoTag(in); got != want {
			t.Errorf("devtoTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDevToRelevantNeedsTheAnchorWords(t *testing.T) {
	kw := "marketing on reddit without getting banned"
	if devtoRelevant("10 email marketing tips for 2027", kw) {
		t.Error("a generic marketing post (one word) was kept")
	}
	if !devtoRelevant("How I market my app on Reddit without getting banned", kw) {
		t.Error("a Reddit marketing post (reddit, banned) was dropped")
	}
	if !devtoRelevant("Syften is too noisy for me", "Syften") {
		t.Error("a one-word keyword needs only that word")
	}
}

// Real results from a customer's 1,156 stored posts (2026-12): loose search
// matches that never name the keyword's distinctive word, next to the posts
// the keyword is for.
func TestAnchorsPresent(t *testing.T) {
	cases := []struct {
		term, text string
		want       bool
	}{
		{"fivetran too expensive", "Fivetran is getting too expensive for us", true},
		{"fivetran too expensive", "Fivetran's pricing doubled overnight", true},
		{"fivetran too expensive", "GPUs are too expensive right now, renting an H100 instead", false},
		{"fivetran too expensive", "Rent in this city is way too expensive", false},
		{"cdc without kafka", "Is there a sane way to do CDC without Kafka for Postgres?", true},
		{"cdc without kafka", "CDC issues new guidance on the flu season", false},
		{"cdc without kafka", "Kafka is the best character in Honkai Star Rail", false},
		{"snowflake bill too high", "Our Snowflake bill is way too high this month", true},
		{"snowflake bill too high", "My electricity bill is too high this winter", false},
		{"too many SIPs", "I have too many SIPs running, should I consolidate my mutual funds?", true},
		{"too many SIPs", "Started one SIP last month", true},
		{"too many SIPs", "Taking too many sips of coffee at work", false},
		{"analytics slowing down postgres", "Analytics queries are slowing down our Postgres primary", true},
		{"analytics slowing down postgres", "Marketing analytics dashboards for football stats", false},
		{"how to screen software engineers", "How do you screen experienced engineers for judgment?", true},
		{"how to screen software engineers", "Screen protector recommendations", false},
		{`"coding test" cheating`, "Candidates cheating on a coding test with AI", true},
		{`"coding test" cheating`, "Cheating on a test while coding", false},
		{"too expensive", "This is too expensive", true}, // only generic words: they stand in
		{"best tools", "anything at all", true},          // stop words only: nothing to check
	}
	for _, c := range cases {
		if got := anchorsPresent(c.text, c.term); got != c.want {
			t.Errorf("anchorsPresent(%q, %q) = %v, want %v", c.text, c.term, got, c.want)
		}
	}
}
