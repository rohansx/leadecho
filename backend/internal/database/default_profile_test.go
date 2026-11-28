package database

import "testing"

// Onboarding creates the brand-mention listener last and the active list is
// newest first, so "the first profile" was the brand listener: every keyword
// added later was scored as a brand mention and marked down for not naming
// the product.
func TestDefaultKeywordProfile(t *testing.T) {
	p := func(id, goal string) MonitoringProfile { return MonitoringProfile{ID: id, Goal: goal} }
	cases := []struct {
		name string
		in   []MonitoringProfile
		want string
	}{
		{"onboarding order, newest first", []MonitoringProfile{p("b", "brand_mentions"), p("c", "content_ideas"), p("s", "competitor_switchers"), p("f", "find_buyers")}, "f"},
		{"no buyer listener", []MonitoringProfile{p("b", "brand_mentions"), p("s", "competitor_switchers")}, "s"},
		{"custom goal beats brand", []MonitoringProfile{p("b", "brand_mentions"), p("x", "")}, "x"},
		{"only brand", []MonitoringProfile{p("b", "brand_mentions")}, "b"},
		{"none", nil, ""},
	}
	for _, c := range cases {
		if got := DefaultKeywordProfile(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
