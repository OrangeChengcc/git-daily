package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gitdaily/api/internal/contracts/github"
)

func Run(ctx context.Context, sync func(context.Context, bool) error) {
	for ctx.Err() == nil {
		err := sync(ctx, false)
		delay := time.Hour
		if err != nil {
			slog.Warn("Top100 synchronization incomplete", "error", err)
			delay = 5 * time.Minute
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				delay = max(delay, time.Until(limited.RetryAt))
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
