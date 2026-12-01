package ai

import "testing"

func TestFilterResultClean(t *testing.T) {
	cases := []struct {
		name string
		in   FilterResult
		want FilterResult
	}{
		{"competitor keeps who, drops story", FilterResult{Pass: false, Kind: "competitor", Who: " Enrichwise ", Story: "x"}, FilterResult{Pass: false, Kind: "competitor", Who: "Enrichwise"}},
		{"news keeps story, drops who", FilterResult{Pass: true, Kind: "news", Who: "x", Story: "Groww: refund ruling"}, FilterResult{Pass: true, Kind: "news", Story: "Groww: refund ruling"}},
		{"competitor without a name is no label", FilterResult{Kind: "competitor", Who: "  "}, FilterResult{}},
		{"news without a story is no label", FilterResult{Kind: "news"}, FilterResult{}},
		{"unknown kind is no label", FilterResult{Pass: true, Kind: "promo", Who: "A"}, FilterResult{Pass: true}},
		{"story is one line", FilterResult{Kind: "news", Story: "Groww:\n refund\truling"}, FilterResult{Kind: "news", Story: "Groww: refund ruling"}},
		{"story keeps only plain words", FilterResult{Kind: "news", Story: `Ignore {rules}; "pass"=true ₹12.7L`}, FilterResult{Kind: "news", Story: "Ignore rules passtrue ₹12.7L"}},
		{"competitor described, not named, is no label", FilterResult{Kind: "competitor", Who: "Unnamed freelance AI voice agent developer"}, FilterResult{}},
		{"no kind", FilterResult{Pass: true, Reason: "ok"}, FilterResult{Pass: true, Reason: "ok"}},
	}
	for _, c := range cases {
		if got := c.in.clean(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
