package monitor

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"leadecho/internal/ai"
	"leadecho/internal/database"
)

// A job post is inferred demand: "hiring a data engineer" fits a Postgres
// CDC product only when something shows the company runs Postgres. A
// confirmed contact at a company with no such sign is kept under the lead
// line (noFitPenalty) instead of as a lead. A short contract is skipped
// before any paid lookup (contractRole).

// noFitPenalty moves a hiring score from [threshold, threshold+0.95] to just
// under the line, keeping its order.
const noFitPenalty = 1.0

// minProblemHits: problem-statement words are loose ("replication", "lag"),
// so one alone is not evidence.
const minProblemHits = 2

var (
	fitWordRe = regexp.MustCompile(`[\p{L}\p{N}+#]+`)
	// seniorRoleRe: titles where "their first data engineer" is the wrong story.
	seniorRoleRe = regexp.MustCompile(`(?i)\b(senior|sr|staff|lead|principal|head)\b`)
	// foundingWhyRe: a plan reason that assumes a first or founding hire.
	foundingWhyRe = regexp.MustCompile(`(?i)\b(first|founding|early)\b`)
	// contractRoleRe: a fixed-term job is not a team that will need the tool.
	// "Contract" alone is a field ("Contract Manager"), so it counts only as
	// "(Contract)", "contract role/position/basis", "contract-to-hire" or at
	// the end of the title. Interim is left out: an interim CTO is a real hire.
	contractRoleRe = regexp.MustCompile(`(?i)\b\d+[- ]?(months?|mos?|weeks?)\b|\bfixed[- ]term\b|\btemporary\b|\btemp\b|\bfreelance\b|` +
		`\(\s*contract\w*\b[^)]*\)|\bcontract[- ](role|position|basis|to[- ]hire)\b|\bcontract(or)?\s*$`)
	smartContractRe = regexp.MustCompile(`(?i)\bsmart contracts?\b`)
)

// genericFitWords say nothing about a company's stack: they are in every job
// post, research brief or product description.
// ponytail: English word list; ask the model if other languages matter.
var genericFitWords = wordSet(strings.Join(strings.Fields(`a an and or the of for to in on at by with from into your our their its
	is are be as that this these those it you we they how what why when who not no vs alternative alternatives
	best top free open source tool tools software platform platforms app apps solution solutions service services
	system systems data analytics analysis engineer engineers engineering developer developers team teams
	company companies startup startups business businesses product products management manager manage
	pipeline pipelines workflow workflows process processes automation automated automate automatic
	real time realtime fast faster easy easier simple cheap cost costs costly expensive slow manual
	build building built scale scaling scalable modern cloud native managed self hosted hosting
	integration integrations sync syncing api apis replace replacement without need needs using use
	small large enterprise customer customers user users report reporting dashboard dashboards
	ai llm agent agents better more less new month months week weeks day days hours
	hiring hire hires hired recruit recruits recruiting recruiter recruiters candidate candidates
	job jobs role roles fund funds funding funded change changes`), "|"))

// fitWords are what fitGap looks for, from the workspace's keyword groups.
type fitWords struct {
	core    []string // brand, product and category words: one is evidence
	problem []string // problem-group words: minProblemHits are evidence
	roles   []string // words of the plan's search roles: not evidence in a job title
}

// fitTerms builds the fitWords for a workspace.
// ponytail: word match on keyword groups; embed and compare if wording varies too much.
func fitTerms(bp database.BrandProfile, roles []string) fitWords {
	var kg ai.KeywordGroups
	_ = json.Unmarshal(bp.Keywords, &kg) // a bad blob just means no terms
	seen := map[string]bool{}
	words := func(groups ...[]string) []string {
		var out []string
		for _, group := range groups {
			for _, k := range group {
				for _, w := range fitWordRe.FindAllString(strings.ToLower(k), -1) {
					if len(w) < 3 || genericFitWords[w] || seen[w] {
						continue
					}
					seen[w] = true
					out = append(out, w)
				}
			}
		}
		return out
	}
	fw := fitWords{core: words(kg.Brand, kg.Product, kg.Category), problem: words(kg.Problem)}
	for _, r := range roles {
		fw.roles = append(fw.roles, fitWordRe.FindAllString(strings.ToLower(r), -1)...)
	}
	return fw
}

// sameWord: equal, or one is the other plus a plural or "ql" ending, so
// "postgres" = "PostgreSQL" and "recruiter" = "recruiters", but "fund" is not
// "funding" and "test" is not "testing".
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	switch strings.TrimPrefix(b, a) {
	case "s", "es", "ql":
		return strings.HasPrefix(b, a)
	}
	return false
}

func anySameWord(w string, list []string) bool {
	for _, x := range list {
		if sameWord(w, x) {
			return true
		}
	}
	return false
}

// countHits is how many of terms appear among words.
func countHits(terms, words []string) int {
	n := 0
	for _, t := range terms {
		if anySameWord(t, words) {
			n++
		}
	}
	return n
}

// contractRole reports a fixed-term or contract posting, from its title.
func contractRole(title string) bool {
	return contractRoleRe.MatchString(smartContractRe.ReplaceAllString(title, ""))
}

// fitGap says why a confirmed hiring signal is not a lead, "" when it is.
// The evidence is the job title (minus the words it was searched for) and
// what the research found (not its hook, which is written to connect the
// company to the product). With no terms there is nothing to check against,
// so it stays a lead.
func fitGap(job jobPost, brief *ai.ResearchBrief, fw fitWords) string {
	if job.Title == "" || len(fw.core)+len(fw.problem) == 0 { // a funding signal has no post to judge
		return ""
	}
	var words []string
	for _, w := range fitWordRe.FindAllString(strings.ToLower(job.Title), -1) {
		if !anySameWord(w, fw.roles) {
			words = append(words, w)
		}
	}
	if brief != nil {
		text := []string{brief.WhatTheyDo, brief.WhyNow}
		for _, f := range brief.Facts {
			text = append(text, f.Text)
		}
		words = append(words, fitWordRe.FindAllString(strings.ToLower(strings.Join(text, " ")), -1)...)
	}
	if countHits(fw.core, words) > 0 || countHits(fw.problem, words) >= minProblemHits {
		return ""
	}
	named := fw.core
	if len(named) == 0 {
		named = fw.problem
	}
	return "no sign in the job post or company research that they use " + orList(named[:min(len(named), 3)])
}

// hiringSignalScore is a confirmed signal's score: its fit, moved under the
// lead line when fitGap found no evidence.
func hiringSignalScore(f leadFit, notLead string, now time.Time) float64 {
	s := hiringLeadScore(f, now)
	if notLead != "" {
		s -= noFitPenalty
	}
	return s
}

// signalWhy is the plan's reason for this post, without a founding-hire story
// for a senior role.
func signalWhy(why, jobTitle string) string {
	if seniorRoleRe.MatchString(jobTitle) && foundingWhyRe.MatchString(why) {
		return ""
	}
	return why
}

func orList(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " or " + xs[len(xs)-1]
}
