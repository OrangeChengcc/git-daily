package favorites

import (
	"context"
	"log/slog"
	"time"
)

func (s *SyncService) RunScheduler(ctx context.Context, interval time.Duration) {
	if s.stars == nil {
		return
	}
	s.runAll(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runAll(ctx)
		}
	}
}

func (s *SyncService) runAll(ctx context.Context) {
	ids, err := s.stars.UserIDs(ctx)
	if err != nil {
		slog.Warn("GitHub favorites sync could not list users", "error", err)
		return
	}
	for _, userID := range ids {
		if err := s.SyncUser(ctx, userID); err != nil && ctx.Err() == nil {
			slog.Warn("GitHub favorites sync failed", "user_id", userID, "error", err)
		}
	}
}
