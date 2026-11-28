package demand

import "testing"

func TestBuildPlan(t *testing.T) {
	themes := []ThemeView{
		{ID: "t22", Title: "First paying customers without ads", Coverage: "covered", People: 23, NewThisWeek: 21},
		{ID: "t2", Title: "Reddit marketing without bans", Coverage: "partial", People: 15, NewThisWeek: 6},
		{ID: "t4", Title: "Marketing channels", Coverage: "outside", People: 17},
		{ID: "t12", Title: "Fully automated outreach", Coverage: "objection", People: 1},
		{ID: "t25", Title: "Track AI recommendations", Coverage: "gap", People: 2},
		{ID: "t18", Title: "Algorithm-change alerts", Coverage: "gap", People: 1},
		{ID: "t3", Title: "Shipped gap", Coverage: "gap", People: 5, Status: "shipped"},
	}
	imp := &Improvements{Items: []Improvement{
		{Title: "Ban-safe guardrails", Kind: "feature", Themes: []string{"t2"}},
		{Title: "Lead with first customers", Kind: "positioning", Themes: []string{"t22", "gone"}},
		{Title: "Rank threads", Kind: "feature"},
		{Title: "Cheap plan", Kind: "pricing"},
	}}
	p := BuildPlan(themes, imp)

	if len(p.ThisWeek) != 3 || len(p.Next) != 1 || p.Next[0].Title != "Cheap plan" {
		t.Fatalf("steps: this week %d, next %+v", len(p.ThisWeek), p.Next)
	}
	if th := p.ThisWeek[1].Themes; len(th) != 1 || th[0].ID != "t22" || th[0].People != 23 {
		t.Errorf("a step links its known themes with their counts, unknown ids dropped: %+v", th)
	}
	if len(p.Watch) != 2 || p.Watch[0].ID != "t25" {
		t.Errorf("watch = open gaps, most asked first, shipped left out: %+v", p.Watch)
	}
	if len(p.Skip) != 2 || p.Skip[0].ID != "t4" {
		t.Errorf("skip = outside and objection, most asked first: %+v", p.Skip)
	}
	if empty := BuildPlan(nil, nil); len(empty.ThisWeek)+len(empty.Watch) != 0 {
		t.Errorf("no data, no plan: %+v", empty)
	}
}
