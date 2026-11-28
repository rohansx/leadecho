package demand

import "sort"

// Plan turns the themes and the suggested changes into what to do now, next,
// what to keep an eye on and what not to build (the Overview and the top of
// the Demand page). No model call: it reorders what is already stored.
type Plan struct {
	ThisWeek []PlanStep  `json:"this_week"`
	Next     []PlanStep  `json:"next"`
	Watch    []PlanTheme `json:"watch"` // open gaps: asked for, not built
	Skip     []PlanTheme `json:"skip"`  // outside the product, or against it
}

// PlanStep is one suggested change with the themes behind it.
type PlanStep struct {
	Title  string      `json:"title"`
	Change string      `json:"change"`
	Kind   string      `json:"kind"`
	Themes []PlanTheme `json:"themes"`
}

// PlanTheme is a theme as a plan line links to it.
type PlanTheme struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Coverage    string `json:"coverage"`
	People      int    `json:"people"`
	NewThisWeek int    `json:"new_this_week"`
}

const (
	planNow    = 3 // suggestions for this week; the rest are next
	planListed = 3 // themes shown under watch and skip
)

// BuildPlan keeps the suggestions in the order the model ranked them.
func BuildPlan(themes []ThemeView, imp *Improvements) Plan {
	byID := make(map[string]PlanTheme, len(themes))
	var watch, skip []PlanTheme
	for _, t := range themes {
		pt := PlanTheme{ID: t.ID, Title: t.Title, Coverage: t.Coverage, People: t.People, NewThisWeek: t.NewThisWeek}
		byID[t.ID] = pt
		if t.Status == "shipped" {
			continue
		}
		switch t.Coverage {
		case "gap":
			watch = append(watch, pt)
		case "outside", "objection":
			skip = append(skip, pt)
		}
	}
	p := Plan{Watch: mostAsked(watch), Skip: mostAsked(skip)}
	if imp == nil {
		return p
	}
	for i, it := range imp.Items {
		step := PlanStep{Title: it.Title, Change: it.Change, Kind: it.Kind}
		for _, id := range it.Themes {
			if t, ok := byID[id]; ok {
				step.Themes = append(step.Themes, t)
			}
		}
		if i < planNow {
			p.ThisWeek = append(p.ThisWeek, step)
		} else {
			p.Next = append(p.Next, step)
		}
	}
	return p
}

func mostAsked(ts []PlanTheme) []PlanTheme {
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].People > ts[j].People })
	if len(ts) > planListed {
		ts = ts[:planListed]
	}
	return ts
}
