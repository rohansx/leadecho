package monitor

import (
	"regexp"
	"strings"
)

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
// tag they return a whole topic ("marketing", "analytics"), and a post that
// has them ("too expensive", "bill too high") is not about the keyword.
var genericWords = map[string]bool{
	"marketing": true, "market": true, "customers": true, "customer": true, "users": true, "user": true,
	"tool": true, "tools": true, "without": true, "with": true, "getting": true, "get": true, "best": true,
	"first": true, "alternative": true, "alternatives": true, "using": true, "use": true, "too": true,
	"many": true, "much": true, "more": true, "less": true, "high": true, "low": true, "down": true, "way": true,
	"slow": true, "slowing": true, "fast": true, "expensive": true, "cheap": true, "cheaper": true,
	"cost": true, "costs": true, "price": true, "pricing": true, "bill": true, "bills": true,
	"data": true, "analytics": true, "software": true, "app": true, "need": true, "help": true,
	"problem": true, "problems": true, "issue": true, "issues": true, "better": true, "like": true,
}

var (
	tokenRe   = regexp.MustCompile(`[A-Za-z0-9]+`)
	quotedRe  = regexp.MustCompile(`"([^"]+)"`)
	acronymRe = regexp.MustCompile(`^[A-Z]{2,}s?$`)
)

// anchor is one distinctive keyword word. An acronym the customer wrote in
// capitals ("SIPs") must appear in capitals, so "small sips" is not a match.
type anchor struct {
	word    string // lower-case, or upper-case without a plural "s" for an acronym
	acronym bool
}

// keywordAnchors splits a keyword into its quoted phrases (lower-case) and
// its anchor words: not stop words, not generic, not "-excluded". With no
// such word, the generic ones stand in ("too expensive" still needs both).
func keywordAnchors(term string) (phrases []string, anchors []anchor) {
	for _, m := range quotedRe.FindAllStringSubmatch(term, -1) {
		if p := strings.Join(tokenRe.FindAllString(strings.ToLower(m[1]), -1), " "); p != "" {
			phrases = append(phrases, p)
		}
	}
	rest := quotedRe.ReplaceAllString(term, " ")
	var kept []string
	for _, f := range strings.Fields(rest) {
		if !strings.HasPrefix(f, "-") {
			kept = append(kept, f)
		}
	}
	// A keyword typed all in capitals says nothing about which words are acronyms.
	caseMeans := strings.ToLower(rest) != rest && strings.ToUpper(rest) != rest
	var fallback []anchor
	seen := map[string]bool{}
	for _, t := range tokenRe.FindAllString(strings.Join(kept, " "), -1) {
		lw := strings.ToLower(t)
		if caseMeans && acronymRe.MatchString(t) {
			a := anchor{word: strings.TrimSuffix(t, "s"), acronym: true}
			if !seen[a.word] {
				seen[a.word] = true
				anchors = append(anchors, a)
			}
			continue
		}
		if len(lw) < 3 || stopWords[lw] || seen[lw] {
			continue
		}
		seen[lw] = true
		if genericWords[lw] {
			fallback = append(fallback, anchor{word: lw})
		} else {
			anchors = append(anchors, anchor{word: lw})
		}
	}
	if len(anchors) == 0 {
		anchors = fallback
	}
	return phrases, anchors
}

// anchorsPresent reports whether text is about the keyword: every quoted
// phrase appears, and the anchor words appear as whole words (any case;
// plural or possessive forms count): the only one when there is one, at
// least two otherwise. Searches on X, HN, LinkedIn, Bluesky and Reddit match
// words loosely, so "fivetran too expensive" returned GPU and rent posts
// that never say Fivetran; each would cost an AI call just to be rejected.
//
// ponytail: whole words and plurals only, no stemming ("slowing" != "slow"),
// no synonyms ("postgres" != "postgresql"). Add an alias table if real
// keywords start losing posts to it.
func anchorsPresent(text, term string) bool {
	phrases, anchors := keywordAnchors(term)
	tokens := tokenRe.FindAllString(text, -1)
	if len(phrases) > 0 {
		joined := " " + strings.ToLower(strings.Join(tokens, " ")) + " "
		for _, p := range phrases {
			if !strings.Contains(joined, " "+p+" ") {
				return false
			}
		}
	}
	if len(anchors) == 0 {
		return true
	}
	lower, exact := map[string]bool{}, map[string]bool{}
	for _, t := range tokens {
		exact[t] = true
		lower[strings.ToLower(t)] = true
	}
	hits := 0
	for _, a := range anchors {
		if a.acronym && (exact[a.word] || exact[a.word+"s"]) || !a.acronym && hasWordForm(lower, a.word) {
			hits++
		}
	}
	return hits >= min(2, len(anchors))
}

// hasWordForm: w, or its plural, or its singular ("sips"/"sip", "boxes"/"box").
func hasWordForm(words map[string]bool, w string) bool {
	return words[w] || words[w+"s"] || words[w+"es"] ||
		(strings.HasSuffix(w, "s") && words[strings.TrimSuffix(w, "s")]) ||
		(strings.HasSuffix(w, "es") && words[strings.TrimSuffix(w, "es")])
}

// devtoTag picks the keyword's most specific word as the Dev.to tag: its
// first anchor ("postgres" for "analytics slowing down postgres"), else the
// first usable word.
func devtoTag(term string) string {
	if _, anchors := keywordAnchors(term); len(anchors) > 0 {
		return strings.ToLower(anchors[0].word)
	}
	return extractFirstWord(term)
}

// devtoRelevant keeps a Dev.to article only when it carries the keyword's
// anchor words (anchorsPresent).
func devtoRelevant(content, term string) bool {
	return anchorsPresent(content, term)
}
