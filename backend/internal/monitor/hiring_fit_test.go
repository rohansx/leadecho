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
	Keywords: []byte(`{"brand":["moonlink"],"product":["postgres to iceberg replication"],
		"category":["change data capture","debezium alternative","postgres cdc"],
		"problem":["data engineers spend months building CDC pipelines"]}`),
}

var cdcRoles = []string{"data engineer", "analytics engineer"}

func TestFitTerms(t *testing.T) {
	terms := fitTerms(cdcProfile, cdcRoles)
	got := strings.Join(terms, " ")
	for _, want := range []string{"postgres", "iceberg", "cdc", "debezium", "moonlink"} {
		if !strings.Contains(" "+got+" ", " "+want+" ") {
			t.Errorf("terms %q miss %q", got, want)
		}
	}
	for _, generic := range []string{"data", "engineer", "engineers", "alternative", "months", "pipelines"} {
		if strings.Contains(" "+got+" ", " "+generic+" ") {
			t.Errorf("terms %q include generic %q", got, generic)
		}
	}
	if fitTerms(database.BrandProfile{Keywords: []byte(`not json`)}, nil) != nil {
		t.Error("a bad keywords blob should give no terms")
	}
}

func TestFitGap(t *testing.T) {
	terms := fitTerms(cdcProfile, cdcRoles)
	research := func(what string, facts ...string) *ai.ResearchBrief {
		b := &ai.ResearchBrief{WhatTheyDo: what, Hook: "They could replicate Postgres to Iceberg."}
		for _, f := range facts {
			b.Facts = append(b.Facts, ai.ResearchFact{Text: f})
		}
		return b
	}
	cases := []struct {
		name     string
		title    string
		brief    *ai.ResearchBrief
		terms    []string
		wantLead bool
		wantWhy  string
	}{
		{"research says PostgreSQL", "Data Engineer", research("First Resonance builds factory software running on PostgreSQL."), terms, true, ""},
		{"fact names Debezium", "Analytics Engineer", research("A fintech.", "Its pipeline team runs Debezium (2026-09)."), terms, true, ""},
		{"title names the tech", "Postgres Data Engineer", nil, terms, true, ""},
		{"no evidence", "Senior Data Engineer", research("A marketplace for vintage furniture."), terms, false, "no sign"},
		{"no research", "Data Engineer", nil, terms, false, "no sign"},
		{"the hook does not count", "Data Engineer", research("A marketplace."), terms, false, "no sign"},
		{"3-month contract", "Data Engineer (3-month contract)", research("Runs on PostgreSQL."), terms, false, "fixed-term"},
		{"fixed-term", "Fixed-Term Analytics Engineer", research("Runs on PostgreSQL."), terms, false, "fixed-term"},
		{"6 months", "Data Engineer - 6 months", research("Runs on PostgreSQL."), terms, false, "fixed-term"},
		{"contractor", "Data Engineer Contractor", research("Runs on PostgreSQL."), terms, false, "fixed-term"},
		{"smart contract is not a contract", "Smart Contract Engineer", research("Runs on PostgreSQL."), terms, true, ""},
		{"no keyword groups: nothing to check", "Data Engineer", nil, nil, true, ""},
		{"funding signal has no post", "", nil, terms, true, ""},
	}
	for _, c := range cases {
		got := fitGap(jobPost{Title: c.title}, c.brief, c.terms)
		if (got == "") != c.wantLead || !strings.Contains(got, c.wantWhy) {
			t.Errorf("%s: fitGap = %q, want lead=%v containing %q", c.name, got, c.wantLead, c.wantWhy)
		}
	}
	if got := fitGap(jobPost{Title: "Data Engineer"}, nil, terms); !strings.Contains(got, "postgres") {
		t.Errorf("reason %q should name the technology", got)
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
// keeping its order among the others.
func TestNoFitScoreUnderLine(t *testing.T) {
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	for _, f := range []leadFit{
		{contact: 3, country: 1, sizeFits: true, posted: now, email: "verified"},
		{contact: 2, email: "catch_all"},
		{country: -1, email: "unverified"},
	} {
		lead := hiringLeadScore(f, now)
		noFit := lead - noFitPenalty
		if lead < leadScoreThreshold || noFit >= leadScoreThreshold || noFit < leadScoreThreshold-noFitPenalty {
			t.Errorf("fit %+v: lead %.2f, no-fit %.2f; want no-fit just under %.1f", f, lead, noFit, leadScoreThreshold)
		}
	}
}
