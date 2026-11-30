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
	}
	for in, want := range cases {
		if got := devtoTag(in); got != want {
			t.Errorf("devtoTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDevToRelevantNeedsTwoKeywordWords(t *testing.T) {
	kw := "marketing on reddit without getting banned"
	if devtoRelevant("10 email marketing tips for 2027", kw) {
		t.Error("a generic marketing post (one word) was kept")
	}
	if !devtoRelevant("How I market my app on Reddit without spamming", kw) {
		t.Error("a Reddit marketing post (market~marketing, reddit, without) was dropped")
	}
	if !devtoRelevant("Syften is too noisy for me", "Syften") {
		t.Error("a one-word keyword needs only that word")
	}
}
