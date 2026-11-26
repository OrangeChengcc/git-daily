package application

import (
	"context"
	"errors"
	"fmt"
	projectsapp "gitdaily/api/internal/contexts/catalog/projects/application"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type coalescingStore struct {
	Store
	keywords, counts, hydrates atomic.Int32
	started                    chan struct{}
	release                    chan struct{}
}

func (s *coalescingStore) Keywords(ctx context.Context, _ string) ([]KeywordCandidate, error) {
	s.keywords.Add(1)
	select {
	case s.started <- struct{}{}:
	default:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.release:
		return []KeywordCandidate{{ProjectID: "owner/first", KeywordScore: 100}}, nil
	}
}
func (s *coalescingStore) CountDocuments(context.Context, string, string) (int64, error) {
	s.counts.Add(1)
	return 0, nil
}

type coalescingReader struct{ calls atomic.Int32 }

func (r *coalescingReader) ProjectsByIDs(context.Context, []string) ([]projectsapp.Project, error) {
	r.calls.Add(1)
	return []projectsapp.Project{{ID: "owner/first"}}, nil
}

func TestSearchCoalescesCompleteRequest(t *testing.T) {
	store := &coalescingStore{started: make(chan struct{}, 8), release: make(chan struct{})}
	reader := &coalescingReader{}
	service := NewService(store, offlineEmbedder("fixture"), nil, reader)
	const callers = 8
	results := make(chan error, callers)
	var wg sync.WaitGroup
	wg.Go(func() { _, err := service.Search(context.Background(), "same query"); results <- err })
	select {
	case <-store.started:
	case <-time.After(2 * time.Second):
		t.Fatal("search did not start")
	}
	for range callers - 1 {
		wg.Go(func() { _, err := service.Search(context.Background(), "same query"); results <- err })
	}
	// Give followers a scheduling turn to join the in-flight singleflight call.
	time.Sleep(50 * time.Millisecond)
	close(store.release)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	if store.keywords.Load() != 1 || store.counts.Load() != 1 || reader.calls.Load() != 1 {
		t.Fatalf("same query was not coalesced: keywords=%d counts=%d hydrate=%d", store.keywords.Load(), store.counts.Load(), reader.calls.Load())
	}
}

type keywordStore struct{ Store }

func (keywordStore) Keywords(context.Context, string) ([]KeywordCandidate, error) {
	return []KeywordCandidate{{ProjectID: "owner/first", KeywordScore: 100}, {ProjectID: "owner/second", KeywordScore: 10}}, nil
}
func (keywordStore) CountDocuments(context.Context, string, string) (int64, error) { return 0, nil }

type projectReader struct {
	ids []string
	err error
}

func (r *projectReader) ProjectsByIDs(_ context.Context, ids []string) ([]projectsapp.Project, error) {
	r.ids = append([]string(nil), ids...)
	return []projectsapp.Project{{ID: "owner/second", Description: "second"}, {ID: "owner/first", Description: "first"}}, r.err
}

func TestSearchHydratesBusinessProjectsThroughReader(t *testing.T) {
	reader := &projectReader{}
	service := NewService(keywordStore{}, offlineEmbedder("fixture-model"), nil, reader)
	result, err := service.Search(context.Background(), "fixture")
	if err != nil || len(result.Projects) != 2 {
		t.Fatal(result, err)
	}
	if !reflect.DeepEqual(reader.ids, []string{"owner/first", "owner/second"}) {
		t.Fatal("reader must receive ranked project IDs", reader.ids)
	}
	if result.Projects[0].ID != "owner/first" || result.Projects[1].ID != "owner/second" {
		t.Fatal("hydration must preserve search ranking", result.Projects)
	}
	reader.err = errors.New("project storage unavailable")
	if _, err := service.Search(context.Background(), "fixture"); !errors.Is(err, reader.err) {
		t.Fatal("project-reader failures must propagate", err)
	}
}

type denyEmbeddingBudget struct{ err error }

func (b denyEmbeddingBudget) AllowEmbedding(context.Context) (bool, error) { return false, b.err }
func TestEmbeddingQuotaFailsClosedBeforePaidCall(t *testing.T) {
	for _, budgetErr := range []error{nil, errors.New("redis offline")} {
		var calls atomic.Int32
		service := NewService(nil, &queryEmbedder{call: func(context.Context, []string) ([][]float32, error) {
			calls.Add(1)
			return [][]float32{testVector(0)}, nil
		}}, nil, nil)
		service.UseEmbeddingBudget(denyEmbeddingBudget{err: budgetErr})
		if _, err := service.queryVector(context.Background(), "random expensive query"); err == nil || calls.Load() != 0 {
			t.Fatal("paid call escaped budget", err, calls.Load())
		}
	}
}
func TestSearchConcurrencyRejectsBeforeDatabase(t *testing.T) {
	service := NewService(nil, nil, nil, nil)
	for range cap(service.searchSlots) {
		service.searchSlots <- struct{}{}
	}
	if _, err := service.Search(context.Background(), "random query"); !errors.Is(err, ErrCapacity) {
		t.Fatal("database concurrency bound failed", err)
	}
}

type offlineEmbedder string

func (m offlineEmbedder) Model() string { return string(m) }
func (offlineEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return nil, fmt.Errorf("embedding not configured")
}
