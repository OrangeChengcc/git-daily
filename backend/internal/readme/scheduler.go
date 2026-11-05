package readme

import (
	"context"
	"log/slog"
	"time"
)

func (s *Service) RunScheduler(ctx context.Context, interval time.Duration) {
	s.run(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.run(ctx)
		}
	}
}

func (s *Service) run(ctx context.Context) {
	if err := s.RenderReadmes(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("README HTML rendering incomplete", "error", err)
	}
	if err := s.SyncReadmes(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("README sync incomplete", "error", err)
	}
}
