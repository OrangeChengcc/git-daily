package application

import (
	"context"
	domain "gitdaily/api/internal/contexts/discovery/daily/domain"
	"log/slog"
	"math/rand/v2"
)

// GenerateToday is the same use case for the scheduler and the one-shot command.
// Reads never generate recommendations or contact GitHub.
func (s *DailyService) GenerateToday(ctx context.Context) (DailyGenerationResult, error) {
	date := s.now().In(PublicationLocation).Format("2006-01-02")
	if !s.validDate(date) {
		return DailyGenerationResult{}, ErrInvalidDailyDate
	}
	result, err := s.store.PublishDaily(ctx, date, func(candidates []domain.DailyCandidate) []string {
		return domain.SelectCandidates(candidates, s.count, rand.Shuffle)
	})
	if err != nil {
		return result, err
	}
	if result.Created && s.cache != nil {
		if err := s.cache.Invalidate(ctx, date); err != nil {
			slog.Warn("daily publication cache invalidation failed", "date", date)
		} else {
			// Bypass any read started before publication when warming the new version.
			s.reads.Forget(date)
			if _, err := s.readThrough(ctx, date); err != nil {
				slog.Warn("daily publication cache warmup failed", "date", date)
			}
		}
	}
	slog.Info("daily recommendations ready", "date", date, "count", result.Count, "created", result.Created)
	return result, nil
}
