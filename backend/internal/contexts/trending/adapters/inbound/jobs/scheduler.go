package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gitdaily/api/internal/contracts/github"
)

func Run(ctx context.Context, sync func(context.Context) error, interval time.Duration, initialDone chan<- struct{}) {
	for {
		err := sync(ctx)
		if initialDone != nil {
			close(initialDone)
			initialDone = nil
		}
		if ctx.Err() != nil {
			return
		}
		delay := interval
		if err != nil {
			slog.Warn("official trending sync incomplete", "error", err)
			delay = min(delay, 5*time.Minute)
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				delay = max(time.Second, time.Until(limited.RetryAt))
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
