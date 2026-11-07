package daily

import (
	"context"
	"log/slog"
	"time"
)

func nextDailyPublication(now time.Time) time.Time {
	now = now.In(dailyLocation)
	publication := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, dailyLocation)
	if !now.Before(publication) {
		publication = publication.AddDate(0, 0, 1)
	}
	return publication
}

// RunDailyScheduler catches up today's missing publication at startup, then
// runs at 00:05 Asia/Shanghai. It never invents selections for missed past days.
func (s *DailyService) RunDailyScheduler(ctx context.Context) {
	slog.Info("daily recommendation scheduler started", "timezone", "Asia/Shanghai", "nextPublication", nextDailyPublication(s.now()).Format(time.RFC3339))
	for ctx.Err() == nil {
		now := s.now().In(dailyLocation)
		today := now.Format("2006-01-02")
		due := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, dailyLocation)
		delay := nextDailyPublication(now).Sub(now)
		if today >= s.startDate && !now.Before(due) {
			generateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			result, err := s.GenerateToday(generateCtx)
			cancel()
			if err != nil {
				slog.Warn("daily recommendation generation failed", "date", today, "error", err)
			}
			if err != nil || result.Count == 0 {
				delay = min(delay, 5*time.Minute)
			}
		}
		// Recompute after generation, so work duration cannot move publication time.
		delay = min(delay, nextDailyPublication(s.now()).Sub(s.now()))
		timer := time.NewTimer(max(delay, time.Second))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
