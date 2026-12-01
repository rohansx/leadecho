package monitor

import (
	"encoding/json"
	"regexp"
	"strings"

	"leadecho/internal/ai"
	"leadecho/internal/database"
)

// A job post is inferred demand: "hiring a data engineer" fits a Postgres
// CDC product only when something shows the company runs Postgres. A
// confirmed contact at a company with no such sign, or hiring for a short
// contract, is kept under the lead line (noFitPenalty) instead of as a lead.

// noFitPenalty moves a hiring score from [threshold, threshold+0.95] to just
// under the line, keeping its order.
const noFitPenalty = 1.0

var (
	fitWordRe = regexp.MustCompile(`[\p{L}\p{N}+#]+`)
	// seniorRoleRe: titles where "their first data engineer" is the wrong story.
	seniorRoleRe = regexp.MustCompile(`(?i)\b(senior|sr|staff|lead|principal|head)\b`)
	// foundingWhyRe: a plan reason that assumes a first or founding hire.
	foundingWhyRe = regexp.MustCompile(`(?i)\b(first|founding|early)\b`)
	// contractRoleRe: a fixed-term job is not a team that will need the tool.
	contractRoleRe  = regexp.MustCompile(`(?i)\b(\d+[- ]?(months?|mos?|weeks?)|fixed[- ]term|contract|contractor|temporary|temp|freelance|interim)\b`)
	smartContractRe = regexp.MustCompile(`(?i)\bsmart contracts?\b`)
)

// genericFitWords say nothing about a company's stack: they are in every job
// post or every product description.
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
	ai llm agent agents better more less new month months week weeks day days hours`), "|"))

// fitTerms are the words that would show a company uses the product's
// technology or has its problem, from the workspace's keyword groups. Words
// in the plan's search roles don't count: the post matched those by
// construction.
// ponytail: word match on keyword groups; embed and compare if wording varies too much.
func fitTerms(bp database.BrandProfile, roles []string) []string {
	var kg ai.KeywordGroups
	_ = json.Unmarshal(bp.Keywords, &kg) // a bad blob just means no terms
	skip := map[string]bool{}
	for _, r := range roles {
		for _, w := range fitWordRe.FindAllString(strings.ToLower(r), -1) {
			skip[w] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, group := range [][]string{kg.Brand, kg.Product, kg.Category, kg.Problem} {
		for _, k := range group {
			for _, w := range fitWordRe.FindAllString(strings.ToLower(k), -1) {
				if len(w) < 3 || genericFitWords[w] || skip[w] || seen[w] {
					continue
				}
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	return out
}

// hasFitEvidence reports whether text names one of the terms. A term of 4+
// letters also matches as a prefix ("postgres" in "PostgreSQL").
func hasFitEvidence(text string, terms []string) bool {
	words := fitWordRe.FindAllString(strings.ToLower(text), -1)
	for _, t := range terms {
		for _, w := range words {
			if w == t || (len(t) >= 4 && strings.HasPrefix(w, t)) {
				return true
			}
		}
	}
	return false
}

// fitGap says why a confirmed hiring signal is not a lead, "" when it is.
// The evidence is the job title and what the research found (not its hook,
// which is written to connect the company to the product). With no terms
// (no keyword groups) there is nothing to check against, so it stays a lead.
func fitGap(job jobPost, brief *ai.ResearchBrief, terms []string) string {
	if title := smartContractRe.ReplaceAllString(job.Title, ""); contractRoleRe.MatchString(title) {
		return "it is a fixed-term or contract role, not a lasting team that would need the product"
	}
	if job.Title == "" || len(terms) == 0 { // a funding signal has no post to judge
		return ""
	}
	text := []string{job.Title}
	if brief != nil {
		text = append(text, brief.WhatTheyDo, brief.WhyNow)
		for _, f := range brief.Facts {
			text = append(text, f.Text)
		}
	}
	if hasFitEvidence(strings.Join(text, " "), terms) {
		return ""
	}
	return "no sign in the job post or company research that they use " + orList(terms[:min(len(terms), 3)])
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
