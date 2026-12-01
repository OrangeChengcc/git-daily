package searchprojects

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/contexts/search/application/indexing"
)

type queryEmbedder struct {
	call func(context.Context, []string) ([][]float32, error)
}

func (*queryEmbedder) Model() string { return "fixture-model" }
func (e *queryEmbedder) Embed(ctx context.Context, input []string) ([][]float32, error) {
	return e.call(ctx, input)
}

// Signals that the caller is waiting for its result, without timing-based sleeps.
type waitingQueryContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (c *waitingQueryContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}
func waitQuery(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("query did not reach expected state")
	}
}

func TestQueryVectorsCoalesceAndIsolateCallerCancellation(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(release) }) }
	defer open()
	embed := &queryEmbedder{call: func(ctx context.Context, _ []string) ([][]float32, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 6*time.Second {
			return nil, errors.New("shared model call must have a bounded deadline")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return [][]float32{testVector(0)}, nil
		}
	}}
	service := New(nil, embed, nil, nil)
	leader, cancel := context.WithCancel(context.Background())
	defer cancel()
	leaderResult := make(chan error, 1)
	go func() { _, err := service.queryVector(leader, "same query"); leaderResult <- err }()
	waitQuery(t, started)
	const followers = 8
	results := make(chan error, followers)
	for range followers {
		ctx := &waitingQueryContext{Context: context.Background(), waiting: make(chan struct{})}
		go func() {
			v, err := service.queryVector(ctx, "same query")
			if err == nil && (len(v) != indexing.Dimensions || v[0] != 1) {
				err = errors.New("wrong shared vector")
			}
			results <- err
		}()
		waitQuery(t, ctx.waiting)
	}
	cancel()
	if err := <-leaderResult; !errors.Is(err, context.Canceled) {
		t.Fatal("caller cancellation not respected", err)
	}
	if calls.Load() != 1 {
		t.Fatal("duplicate model requests", calls.Load())
	}
	open()
	for range followers {
		if err := <-results; err != nil {
			t.Fatal("leader cancellation affected another caller", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("followers did not share the model request", calls.Load())
	}
}

func TestQueryVectorCapacityCountsDistinctQueriesAndFailuresCanRetry(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{}, 8)
	release := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(release) }) }
	defer open()
	embed := &queryEmbedder{call: func(ctx context.Context, _ []string) ([][]float32, error) {
		calls.Add(1)
		started <- struct{}{}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return [][]float32{testVector(0)}, nil
		}
	}}
	service := New(nil, embed, nil, nil)
	results := make(chan error, 5)
	for i := range 4 {
		go func() { _, err := service.queryVector(context.Background(), fmt.Sprint(i)); results <- err }()
		waitQuery(t, started)
	}
	ctx := &waitingQueryContext{Context: context.Background(), waiting: make(chan struct{})}
	go func() { _, err := service.queryVector(ctx, "0"); results <- err }()
	waitQuery(t, ctx.waiting)
	if _, err := service.queryVector(context.Background(), "overflow"); err == nil {
		t.Fatal("distinct query bypassed the capacity limit")
	}
	if calls.Load() != 4 {
		t.Fatal("duplicate query consumed another model slot", calls.Load())
	}
	open()
	for range 5 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	var attempts atomic.Int32
	retryService := New(nil, &queryEmbedder{call: func(context.Context, []string) ([][]float32, error) {
		if attempts.Add(1) == 1 {
			return nil, errors.New("temporary provider failure")
		}
		return [][]float32{testVector(0)}, nil
	}}, nil, nil)
	if _, err := retryService.queryVector(context.Background(), "retry"); err == nil {
		t.Fatal("provider failure lost")
	}
	if _, err := retryService.queryVector(context.Background(), "retry"); err != nil || attempts.Load() != 2 {
		t.Fatal("failed call poisoned subsequent requests", err)
	}
}

type queryMemoryCache struct {
	mu     sync.Mutex
	values map[string][]float32
}

func (c *queryMemoryCache) Get(_ context.Context, key string) ([]float32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok
}
func (c *queryMemoryCache) Set(_ context.Context, key string, v []float32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = v
}
func TestCompletedQueryVectorsUseCache(t *testing.T) {
	var calls atomic.Int32
	cache := &queryMemoryCache{values: map[string][]float32{}}
	service := New(nil, &queryEmbedder{call: func(context.Context, []string) ([][]float32, error) {
		calls.Add(1)
		return [][]float32{testVector(0)}, nil
	}}, cache, nil)
	for range 2 {
		if _, err := service.queryVector(context.Background(), "cached"); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("completed vector was not reused", calls.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.queryVector(ctx, "cached"); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled caller should return immediately", err)
	}
}
