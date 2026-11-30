package monitor

import "strings"

// Source search quality: HN's search matches loose words and Dev.to only
// filters by one tag, so both returned mostly posts that had nothing to do
// with the keyword (dogfood audit, 2026-11-28).

// hnQuery searches a multi-word keyword as an exact phrase. A term that
// already has quotes (a brand word the scan quoted) is left as it is.
func hnQuery(term string) string {
	term = strings.TrimSpace(term)
	if strings.Contains(term, `"`) || len(strings.Fields(term)) < 2 {
		return term
	}
	return `"` + strings.Join(strings.Fields(term), " ") + `"`
}

// isHNLaunch: a "Show HN" / "Launch HN" story is someone launching their own
// product, which the scorer rates 0-3; it is never someone asking.
func isHNLaunch(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	return strings.HasPrefix(t, "show hn") || strings.HasPrefix(t, "launch hn")
}

// genericWords are too broad to stand for a keyword on their own: as a Dev.to
// tag they return a whole topic ("marketing"), and they don't show a post is
// about the keyword.
var genericWords = map[string]bool{
	"marketing": true, "market": true, "customers": true, "customer": true, "users": true, "user": true,
	"tool": true, "tools": true, "without": true, "with": true, "getting": true, "best": true,
	"first": true, "alternative": true, "alternatives": true, "using": true, "the": true, "and": true,
	"for": true, "how": true, "your": true, "you": true, "what": true, "from": true, "too": true,
}

// keywordWords are the keyword's meaningful words: lowercased, 3+ letters,
// trimmed of punctuation.
func keywordWords(term string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(term)) {
		w = strings.Trim(w, ".,;:!?\"'()[]{}")
		if len(w) >= 3 && !(w == "how" || w == "the" || w == "and" || w == "for" || w == "you") {
			out = append(out, w)
		}
	}
	return out
}

// devtoTag picks the keyword's most specific word as the Dev.to tag: the
// first one that is not generic, else the first usable word (as before).
func devtoTag(term string) string {
	for _, w := range keywordWords(term) {
		if !genericWords[w] {
			return w
		}
	}
	return extractFirstWord(term)
}

// devtoRelevant keeps a Dev.to article only when it mentions at least two of
// the keyword's words (all of them for a shorter keyword). Words match on
// their first five letters, so "market" counts for "marketing".
func devtoRelevant(content, term string) bool {
	words := keywordWords(term)
	if len(words) == 0 {
		return true
	}
	need := min(2, len(words))
	lower := strings.ToLower(content)
	hits := 0
	for _, w := range words {
		stem := w[:min(len(w), 5)]
		if strings.Contains(lower, stem) {
			hits++
		}
	}
	return hits >= need
}
