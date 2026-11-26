package jobs

import (
	"context"
	"gitdaily/api/internal/process/projecttasks/application"
	"log/slog"
	"sync"
	"time"
)

// Lane gives each upstream its own capacity and deadline. All lanes share the
// same lifecycle and scheduling behavior; business modules only run one batch.
type Lane struct {
	Kind            application.Kind
	Interval        time.Duration
	Timeout         time.Duration
	Drain           bool
	StartAfter      <-chan struct{}
	Prepare         func(context.Context) error
	PrepareInterval time.Duration // Zero prepares once; positive values repeat after a successful preparation.
	Run             func(context.Context) (int, error)
}

func RunScheduler(ctx context.Context, lanes []Lane) {
	var workers sync.WaitGroup
	for _, lane := range lanes {
		if lane.Run == nil {
			continue
		}
		workers.Add(1)
		go func(lane Lane) { defer workers.Done(); runLane(ctx, lane) }(lane)
	}
	workers.Wait()
}

func runLane(ctx context.Context, lane Lane) {
	if lane.Interval <= 0 {
		lane.Interval = time.Minute
	}
	if lane.Timeout <= 0 {
		lane.Timeout = 5 * time.Minute
	}
	if lane.StartAfter != nil {
		select {
		case <-ctx.Done():
			return
		case <-lane.StartAfter:
		}
	}
	prepared := lane.Prepare == nil
	var preparedAt time.Time
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, lane.Timeout)
		var err error
		if lane.Prepare != nil && (!prepared || (lane.PrepareInterval > 0 && time.Since(preparedAt) >= lane.PrepareInterval)) {
			err = lane.Prepare(batchCtx)
			prepared = err == nil
			if prepared {
				preparedAt = time.Now()
			}
		}
		completed := 0
		if err == nil {
			completed, err = lane.Run(batchCtx)
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("project task batch incomplete", "type", lane.Kind, "error", err)
		}
		delay := lane.Interval
		if err == nil && lane.Drain && completed > 0 {
			delay = time.Second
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
