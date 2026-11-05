package projects

import (
	"context"
	"log/slog"
	"time"
)

func (s *Service) RunScheduler(ctx context.Context, interval time.Duration) {
	// Run on startup too: first access does not have to trigger a GitHub request.
	s.runSync(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runSync(ctx)
		}
	}
}

func (s *Service) runSync(ctx context.Context) {
	if err := s.Sync(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("GitHub sync incomplete", "error", err)
	}
}
