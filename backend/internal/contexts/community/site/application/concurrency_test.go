package application

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/adapters/outbound/github"
)

type delayedRevisionCache struct {
	RepositoryCache
	entered chan struct{}
	release chan struct{}
}

func (c *delayedRevisionCache) Revision(ctx context.Context) string {
	c.entered <- struct{}{}
	select {
	case <-ctx.Done():
		return ""
	case <-c.release:
		return "0"
	}
}

func TestFreshReadsDoNotSerializeRedisLatency(t *testing.T) {
	const readers = 8
	cache := &delayedRevisionCache{entered: make(chan struct{}, readers), release: make(chan struct{})}
	service := NewService(nil, cache)
	now := time.Now().UTC()
	service.last = &RepositorySnapshot{Repository: RepositoryID, HTMLURL: RepositoryURL, Stars: 42, UpdatedAt: now}
	service.lastRevision = "0"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for range readers {
		wg.Go(func() {
			result, err := service.Get(ctx)
			if err != nil || result.Stars != 42 {
				t.Error(result, err)
			}
		})
	}
	for range readers {
		select {
		case <-cache.entered:
		case <-ctx.Done():
			close(cache.release)
			wg.Wait()
			t.Fatal("fresh callers queued behind another caller's Redis read")
		}
	}
	close(cache.release)
	wg.Wait()
}

type blockedSource struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (s *blockedSource) GetRepository(ctx context.Context, _ string) (github.Repository, error) {
	s.calls.Add(1)
	s.entered <- struct{}{}
	select {
	case <-ctx.Done():
		return github.Repository{}, ctx.Err()
	case <-s.release:
		stars := int64(42)
		return github.Repository{Stars: &stars}, nil
	}
}

func TestRefreshWaiterCanCancelAndInvalidationSurvivesInflightRefresh(t *testing.T) {
	source := &blockedSource{entered: make(chan struct{}, 2), release: make(chan struct{})}
	service := NewService(source, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := service.Get(ctx); done <- err }()
	select {
	case <-source.entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	waiter, stop := context.WithCancel(ctx)
	canceled := make(chan error, 1)
	go func() { _, err := service.Get(waiter); canceled <- err }()
	stop()
	select {
	case err := <-canceled:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("refresh waiter cannot cancel")
	}
	if err := service.Invalidate(ctx); err != nil {
		t.Fatal(err)
	}
	close(source.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if source.calls.Load() != 2 {
		t.Fatal("in-flight refresh swallowed invalidation", source.calls.Load())
	}
}

func TestCanceledRefreshDoesNotStartFailureCooldown(t *testing.T) {
	source := &blockedSource{entered: make(chan struct{}, 2), release: make(chan struct{})}
	service := NewService(source, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := service.Get(ctx); done <- err }()
	select {
	case <-source.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("refresh did not start")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(source.release)
	result, err := service.Get(context.Background())
	if err != nil || result.Stars != 42 || source.calls.Load() != 2 {
		t.Fatal("leader cancellation poisoned next caller", result, err)
	}
}
