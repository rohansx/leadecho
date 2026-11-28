package database

// keywordGoalRank orders listener goals for a keyword added without one:
// buyers first, brand mentions last. Unknown goals rank between them.
var keywordGoalRank = map[string]int{"find_buyers": 0, "competitor_switchers": 1, "content_ideas": 2, "brand_mentions": 4}

// DefaultKeywordProfile picks the listener a new keyword joins when none was
// chosen (the keyword judge, the add-keyword form). A brand-mention listener
// skips posts that never name the product, so a buyer phrase put there is
// scored down; it is used only when nothing else is active. "" when none.
func DefaultKeywordProfile(profiles []MonitoringProfile) string {
	best, bestRank := "", 99
	for _, p := range profiles {
		rank, ok := keywordGoalRank[p.Goal]
		if !ok {
			rank = 3
		}
		if rank < bestRank {
			best, bestRank = p.ID, rank
		}
	}
	return best
}
