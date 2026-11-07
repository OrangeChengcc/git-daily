package projecttasks

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestSchedulerLanesAreIndependentAndCancelTogether(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started := make(chan struct{})
	var second atomic.Bool
	RunScheduler(ctx, []Lane{
		{Kind: Metadata, Run: func(ctx context.Context) (int, error) { close(started); <-ctx.Done(); return 0, ctx.Err() }},
		{Kind: Search, Run: func(ctx context.Context) (int, error) {
			select {
			case <-started:
				second.Store(true)
				cancel()
			case <-ctx.Done():
			}
			return 0, nil
		}},
	})
	if !second.Load() {
		t.Fatal("one blocked lane prevented another from running")
	}
}

func TestSchedulerRetriesPreparationAndWaitsForBarrier(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	barrier := make(chan struct{})
	var prepared, ran atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		RunScheduler(ctx, []Lane{{Kind: Search, Interval: time.Millisecond, StartAfter: barrier,
			Prepare: func(context.Context) error {
				if prepared.Add(1) == 1 {
					return errors.New("retry")
				}
				return nil
			},
			Run: func(context.Context) (int, error) { ran.Add(1); cancel(); return 0, nil },
		}})
	}()
	if prepared.Load() != 0 || ran.Load() != 0 {
		t.Fatal("barrier was bypassed")
	}
	close(barrier)
	<-done
	if prepared.Load() != 2 || ran.Load() != 1 {
		t.Fatal(prepared.Load(), ran.Load())
	}
}

func TestSchedulerDrainsSuccessfulBatches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var runs int
	RunScheduler(ctx, []Lane{{Kind: Description, Interval: time.Hour, Drain: true, Run: func(context.Context) (int, error) {
		runs++
		if runs == 2 {
			cancel()
		}
		return 1, nil
	}}})
	if runs != 2 {
		t.Fatal("draining waited for the normal poll interval", runs)
	}
}

func TestSchedulerRepeatsSuccessfulPreparationEveryDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started := time.Now()
		var scans []time.Time
		RunScheduler(ctx, []Lane{{Kind: Search, Interval: time.Minute, PrepareInterval: 24 * time.Hour,
			Prepare: func(context.Context) error { scans = append(scans, time.Now()); return nil },
			Run: func(context.Context) (int, error) {
				if time.Since(started) < 24*time.Hour && len(scans) != 1 {
					t.Fatal("scanned content before the next day", scans)
				}
				if len(scans) == 3 {
					cancel()
				}
				return 0, nil
			},
		}})
		if len(scans) != 3 || scans[0] != started || scans[1].Sub(scans[0]) != 24*time.Hour || scans[2].Sub(scans[1]) != 24*time.Hour {
			t.Fatal("expected startup scan and scans every 24 hours", scans)
		}
	})
}

func TestSchedulerRetriesFailedDailyPreparationWithoutWaitingAnotherDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started := time.Now()
		var scans []time.Time
		RunScheduler(ctx, []Lane{{Kind: Search, Interval: time.Minute, PrepareInterval: 24 * time.Hour,
			Prepare: func(context.Context) error {
				scans = append(scans, time.Now())
				if len(scans) == 2 {
					return errors.New("temporary database failure")
				}
				return nil
			},
			Run: func(context.Context) (int, error) {
				if time.Since(started) == 24*time.Hour {
					t.Fatal("consumed work after a failed scan")
				}
				if len(scans) == 3 {
					cancel()
				}
				return 0, nil
			},
		}})
		if len(scans) != 3 || scans[1].Sub(scans[0]) != 24*time.Hour || scans[2].Sub(scans[1]) != time.Minute {
			t.Fatal("failed daily scan did not retry on the worker interval", scans)
		}
	})
}

func TestRetryDelay(t *testing.T) {
	for _, kind := range []Kind{Metadata, Readme} {
		if RetryDelay(kind, 1) != time.Hour || RetryDelay(kind, 2) != time.Hour || RetryDelay(kind, 3) != 6*time.Hour {
			t.Fatal(kind)
		}
	}
	for _, kind := range []Kind{Description, Search} {
		if RetryDelay(kind, 0) != time.Minute || RetryDelay(kind, 3) != 4*time.Minute || RetryDelay(kind, 100) != 32*time.Minute {
			t.Fatal(kind)
		}
	}
}
