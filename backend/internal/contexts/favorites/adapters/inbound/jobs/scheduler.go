package jobs

import (
	"context"
	"time"
)

func Run(ctx context.Context, runAll func(context.Context), interval time.Duration) {
	runAll(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runAll(ctx)
		}
	}
}
