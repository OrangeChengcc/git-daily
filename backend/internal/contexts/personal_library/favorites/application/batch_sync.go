package application

import (
	"context"
	"log/slog"
)

// SyncAll reconciles favorites for each user with a connected GitHub account.
func (s *SyncService) SyncAll(ctx context.Context) {
	if s.stars == nil {
		return
	}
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
