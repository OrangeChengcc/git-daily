package jobs

import (
	"context"
	"gitdaily/api/internal/contexts/discovery/application/queries/listdaily"
	"gitdaily/api/internal/contexts/discovery/application/usecases/generatedaily"
	"log/slog"
	"time"
)

func NextPublication(now time.Time) time.Time {
	now = now.In(listdaily.PublicationLocation)
	publication := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, listdaily.PublicationLocation)
	if !now.Before(publication) {
		publication = publication.AddDate(0, 0, 1)
	}
	return publication
}

// Run catches up today's missing publication at startup, then
// runs at 00:05 Asia/Shanghai. It never invents selections for missed past days.
func Run(ctx context.Context, generate func(context.Context) (generatedaily.GenerationResult, error), startDate string, nowAt func() time.Time) {
	slog.Info("daily recommendation scheduler started", "timezone", "Asia/Shanghai", "nextPublication", NextPublication(nowAt()).Format(time.RFC3339))
	for ctx.Err() == nil {
		now := nowAt().In(listdaily.PublicationLocation)
		today := now.Format("2006-01-02")
		due := time.Date(now.Year(), now.Month(), now.Day(), 0, 5, 0, 0, listdaily.PublicationLocation)
		delay := NextPublication(now).Sub(now)
		if today >= startDate && !now.Before(due) {
			generateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			result, err := generate(generateCtx)
			cancel()
			if err != nil {
				slog.Warn("daily recommendation generation failed", "date", today, "error", err)
			}
			if err != nil || result.Count == 0 {
				delay = min(delay, 5*time.Minute)
			}
		}
		// Recompute after generation, so work duration cannot move publication time.
		delay = min(delay, NextPublication(nowAt()).Sub(nowAt()))
		timer := time.NewTimer(max(delay, time.Second))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
