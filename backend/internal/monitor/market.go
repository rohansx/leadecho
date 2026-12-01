package monitor

import (
	"context"
	"time"

	"leadecho/internal/ai"
)

// Market talk: the noise filter also labels competitors promoting themselves
// and retold news stories (database/market_queries.go). Labels never change
// whether a post passes or how it scores, and a failure here never stops scoring.

const (
	marketStoryWindow = 7 * 24 * time.Hour
	marketStoryLimit  = 20 // each is ~10 uncached input tokens on every filtered post
)

// marketStories are this week's story names, which the filter reuses so
// retellings of one event group together. None without a product.
func (m *Monitor) marketStories(ctx context.Context, wsID, about string) []string {
	if about == "" {
		return nil
	}
	stories, err := m.q.ListMarketStories(ctx, wsID, time.Now().Add(-marketStoryWindow), marketStoryLimit)
	if err != nil {
		m.logger.Warn().Err(err).Str("workspace_id", wsID).Msg("market: failed to list stories")
		return nil
	}
	return stories
}

// recordMarket stores the filter's label. An unlabelled post is cleared only
// on an operator re-score: a new post has nothing to clear.
func (m *Monitor) recordMarket(ctx context.Context, a mentionAlert, fr *ai.FilterResult) {
	if fr == nil || (fr.Kind == "" && !operatorRescore(ctx)) {
		return
	}
	if err := m.q.SetMentionMarket(ctx, a.WorkspaceID, a.ID, fr.Kind, fr.Who, fr.Story); err != nil {
		m.logger.Warn().Err(err).Str("mention_id", a.ID).Msg("market: failed to store label")
	}
}
