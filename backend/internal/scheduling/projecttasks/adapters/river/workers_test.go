package riverjobs

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river"
)

func TestTrendingWorkerRunsCallbackAndReleasesMetadataBarrier(t *testing.T) {
	ready := make(chan struct{})
	var calls atomic.Int32
	worker := &trendingWorker{
		ready:  ready,
		once:   &sync.Once{},
		syncFn: func(context.Context) error { calls.Add(1); return nil },
	}
	if err := worker.Work(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	default:
		t.Fatal("trending worker did not release metadata barrier")
	}
	if calls.Load() != 1 {
		t.Fatal("trending callback was not called")
	}
}

func TestDailyWorkerSnoozesUntilNextPublication(t *testing.T) {
	now := time.Date(2026, 11, 6, 0, 5, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60))
	worker := &dailyWorker{
		now:      func() time.Time { return now },
		generate: func(context.Context) (int, error) { return 10, nil },
		schedule: func(time.Time) (bool, time.Time) { return true, now.Add(24 * time.Hour) },
	}
	err := worker.Work(context.Background(), nil)
	var snooze *river.JobSnoozeError
	if !errors.As(err, &snooze) || snooze.Duration != 24*time.Hour {
		t.Fatalf("daily worker error = %v", err)
	}
}
