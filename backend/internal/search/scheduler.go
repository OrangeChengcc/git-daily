package search

import (
	"context"
	"log/slog"
	"time"
)

func (s *Service) RunScheduler(ctx context.Context) {
	for {
		if err := s.IndexAll(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("search indexing incomplete", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
