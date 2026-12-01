package monitor

import (
	"strings"
	"testing"
	"time"

	"leadecho/internal/ai"
	"leadecho/internal/database"
)

// A Postgres-to-Iceberg CDC product, as onboarding stores it.
var cdcProfile = database.BrandProfile{
	Product: "Moonlink",
	Keywords: []byte(`{"brand":["moonlink"],"product":["postgresql to iceberg replication"],
		"category":["change data capture","debezium alternative","postgres cdc"],
		"problem":["replication lag breaks warehouse freshness"]}`),
}

var cdcRoles = []string{"data engineer", "analytics engineer", "database administrators"}

func has(list []string, w string) bool {
	for _, x := range list {
		if x == w {
			return true
		}
	}
	return false
}

func TestFitTerms(t *testing.T) {
	fw := fitTerms(cdcProfile, cdcRoles)
	for _, want := range []string{"postgresql", "iceberg", "cdc", "debezium", "moonlink", "replication"} {
		if !has(fw.core, want) {
			t.Errorf("core %q misses %q", fw.core, want)
		}
	}
	for _, generic := range []string{"data", "engineer", "alternative", "change"} {
		if has(fw.core, generic) {
			t.Errorf("core %q includes generic %q", fw.core, generic)
		}
	}
	if !has(fw.problem, "lag") || has(fw.problem, "replication") {
		t.Errorf("problem %q: want its own words only, not the core's", fw.problem)
	}
	if got := fitTerms(database.BrandProfile{Keywords: []byte(`not json`)}, nil); len(got.core)+len(got.problem) != 0 {
		t.Error("a bad keywords blob should give no terms")
	}
}

func TestSameWord(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"postgres", "postgresql", true},
		{"postgresql", "postgres", true},
		{"recruiter", "recruiters", true},
		{"database", "databases", true},
		{"fund", "funding", false},
		{"fund", "funded", false},
		{"test", "testing", false},
		{"code", "codebase", false},
		{"invest", "investors", false},
	}
	for _, c := range cases {
		if got := sameWord(c.a, c.b); got != c.want {
			t.Errorf("sameWord(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestFitGap(t *testing.T) {
	fw := fitTerms(cdcProfile, cdcRoles)
	research := func(what string, facts ...string) *ai.ResearchBrief {
		b := &ai.ResearchBrief{WhatTheyDo: what, Hook: "They could replicate Postgres to Iceberg."}
		for _, f := range facts {
			b.Facts = append(b.Facts, ai.ResearchFact{Text: f})
		}
		return b
	}
	// Words of roles the post was searched for: "database" is one.
	dbRoles := fitTerms(database.BrandProfile{Keywords: []byte(`{"category":["database replication"]}`)}, []string{"database administrator"})
	fundProfile := fitTerms(database.BrandProfile{Keywords: []byte(`{"category":["fund accounting","load test"]}`)}, nil)
	cases := []struct {
		name     string
		title    string
		brief    *ai.ResearchBrief
		fw       fitWords
		wantLead bool
	}{
		{"research says PostgreSQL", "Data Engineer", research("First Resonance builds factory software running on PostgreSQL."), fw, true},
		{"research says Postgres, term is postgresql", "Data Engineer", research("Their stack is Postgres and dbt."), fw, true},
		{"fact names Debezium", "Analytics Engineer", research("A fintech.", "Its pipeline team runs Debezium (2026-09)."), fw, true},
		{"title names the tech", "Postgres Data Engineer", nil, fw, true},
		{"no evidence", "Senior Data Engineer", research("A marketplace for vintage furniture."), fw, false},
		{"no research", "Data Engineer", nil, fw, false},
		{"the hook does not count", "Data Engineer", research("A marketplace."), fw, false},
		{"one problem word is not enough", "Data Engineer", research("A store whose reports lag."), fw, false},
		{"two problem words are", "Data Engineer", research("A store whose warehouse reports lag."), fw, true},
		{"role word in the title is not evidence", "Database Administrator", research("A marketplace."), dbRoles, false},
		{"role word in the research still counts", "Database Administrator", research("Runs a large database."), dbRoles, true},
		{"funding is not fund", "Data Engineer", research("Raised new funding in 2026-10."), fundProfile, false},
		{"testing is not test", "Data Engineer", research("Hiring for testing."), fundProfile, false},
		{"no keyword groups: nothing to check", "Data Engineer", nil, fitWords{}, true},
		{"funding signal has no post", "", nil, fw, true},
	}
	for _, c := range cases {
		got := fitGap(jobPost{Title: c.title}, c.brief, c.fw)
		if (got == "") != c.wantLead {
			t.Errorf("%s: fitGap = %q, want lead=%v", c.name, got, c.wantLead)
		}
	}
	if got := fitGap(jobPost{Title: "Data Engineer"}, nil, fw); !strings.Contains(got, "postgresql") {
		t.Errorf("reason %q should name the technology", got)
	}
}

func TestContractRole(t *testing.T) {
	cases := []struct {
		title string
		want  bool
	}{
		{"Data Engineer (3-month contract)", true},
		{"Data Engineer - 6 months", true},
		{"Data Engineer (Contract)", true},
		{"Data Engineer, Contract", true},
		{"Data Engineer Contractor", true},
		{"Analytics Engineer - contract-to-hire", true},
		{"Data Engineer, contract role", true},
		{"Fixed-Term Analytics Engineer", true},
		{"Temporary Data Analyst", true},
		{"Freelance Data Engineer", true},
		{"Contract Manager", false},
		{"Contract Analyst", false},
		{"Interim CTO", false},
		{"Smart Contract Engineer", false},
		{"Data Engineer", false},
	}
	for _, c := range cases {
		if got := contractRole(c.title); got != c.want {
			t.Errorf("contractRole(%q) = %v, want %v", c.title, got, c.want)
		}
	}
}

func TestSignalWhySeniority(t *testing.T) {
	const founding = "A startup hiring its first data or analytics engineers is building an analytics stack."
	const plain = "Teams hiring data engineers are building pipelines."
	cases := []struct {
		title, why, want string
	}{
		{"Data Engineer", founding, founding},
		{"Senior Data Engineer", founding, ""},
		{"Sr. Data Engineer", founding, ""},
		{"Staff Analytics Engineer", founding, ""},
		{"Lead Data Engineer", founding, ""},
		{"Principal Data Engineer", founding, ""},
		{"Head of Data", founding, ""},
		{"Senior Data Engineer", plain, plain},
	}
	for _, c := range cases {
		if got := signalWhy(c.why, c.title); got != c.want {
			t.Errorf("signalWhy(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

// Without evidence a confirmed hiring signal scores under the lead line,
// keeping its order; with evidence it is a lead.
func TestHiringSignalScoreNeedsEvidence(t *testing.T) {
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	fw := fitTerms(cdcProfile, cdcRoles)
	none := fitGap(jobPost{Title: "Data Engineer"}, &ai.ResearchBrief{WhatTheyDo: "A furniture marketplace."}, fw)
	some := fitGap(jobPost{Title: "Data Engineer"}, &ai.ResearchBrief{WhatTheyDo: "Runs on PostgreSQL."}, fw)
	fits := []leadFit{
		{contact: 3, country: 1, sizeFits: true, posted: now, email: "verified"},
		{contact: 2, email: "catch_all"},
		{country: -1, email: "unverified"},
	}
	prev := 100.0
	for _, f := range fits {
		lead, noFit := hiringSignalScore(f, some, now), hiringSignalScore(f, none, now)
		if lead < leadScoreThreshold {
			t.Errorf("fit %+v with evidence: %.2f, want a lead", f, lead)
		}
		if noFit >= leadScoreThreshold || noFit < leadScoreThreshold-noFitPenalty {
			t.Errorf("fit %+v without evidence: %.2f, want just under %.1f", f, noFit, leadScoreThreshold)
		}
		if noFit >= prev {
			t.Errorf("order lost: %.2f after %.2f", noFit, prev)
		}
		prev = noFit
	}
}
