package syncfavorites

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/contexts/favorites/application/usecases/addfavorite"
	"gitdaily/api/internal/contexts/favorites/application/userlock"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"gitdaily/api/internal/shared/github"
)

type mutationStore struct {
	Store
	added, removed atomic.Int32
}

func (*mutationStore) GitHubPath(context.Context, string) (string, error)     { return "current/repo", nil }
func (s *mutationStore) Add(context.Context, string, string) error            { s.added.Add(1); return nil }
func (s *mutationStore) Remove(context.Context, string, string) error         { s.removed.Add(1); return nil }
func (*mutationStore) RemoveMissing(context.Context, string, time.Time) error { return nil }

type operationStars struct {
	Stars
	write func(context.Context, string, string) error
	list  func(context.Context, string) ([]favoritesapi.StarredRepository, error)
}

func (s operationStars) Add(ctx context.Context, user, path string) error {
	return s.write(ctx, user, path)
}

func (s operationStars) List(ctx context.Context, user string) ([]favoritesapi.StarredRepository, error) {
	return s.list(ctx, user)
}

type batchMutationStore struct {
	mutationStore
	resolved    []ResolvedProject
	findCalls   atomic.Int32
	batchCalls  atomic.Int32
	legacyCalls atomic.Int32
	items       []SyncedFavorite
}

func (s *batchMutationStore) FindProjects(context.Context, []favoritesapi.StarredRepository) ([]ResolvedProject, error) {
	s.findCalls.Add(1)
	return s.resolved, nil
}

func (s *batchMutationStore) AddSynced(context.Context, string, string, time.Time) error {
	s.legacyCalls.Add(1)
	return nil
}

func (s *batchMutationStore) AddSyncedBatch(_ context.Context, _ string, items []SyncedFavorite) error {
	s.batchCalls.Add(1)
	s.items = append([]SyncedFavorite(nil), items...)
	return nil
}

type noopProjectWriter struct{}

func (noopProjectWriter) Save(context.Context, string, github.Repository) error { return nil }

func TestSyncIsolatesUsersAndSerializesTheirMutations(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	entered := make(chan string, 2)
	release := make(chan struct{})
	defer close(release)
	store := &mutationStore{}
	var writes atomic.Int32
	upstream := operationStars{list: func(ctx context.Context, user string) ([]favoritesapi.StarredRepository, error) {
		entered <- user
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, nil
		}
	}, write: func(context.Context, string, string) error { writes.Add(1); return nil }}
	locker := &userlock.Locker{}
	service := New(store, upstream, nil, nil, locker)
	add := addfavorite.New(store, upstream, locker)
	done := make(chan error, 2)
	go func() { done <- service.SyncUser(ctx, "alice") }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("first sync did not start")
	}
	go func() { done <- service.SyncUser(ctx, "bob") }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("different users were serialized")
	}
	// Alice's write cannot run while her list snapshot is being reconciled.
	waiting, stop := context.WithCancel(ctx)
	stop()
	if err := add.Execute(waiting, "alice", "stable/repo"); !errors.Is(err, context.Canceled) {
		t.Fatal("lock wait ignored cancellation", err)
	}
	if writes.Load() != 0 || store.added.Load() != 0 {
		t.Fatal("write raced with full sync")
	}
	release <- struct{}{}
	release <- struct{}{}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err := add.Execute(ctx, "alice", "stable/repo"); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 1 || store.added.Load() != 1 {
		t.Fatal("missing mutation after sync")
	}
}

func TestSyncUsesBatchProjectResolutionAndFavoriteUpsert(t *testing.T) {
	store := &batchMutationStore{resolved: []ResolvedProject{{GitHubID: 1, RepositoryPath: "owner/one", ProjectID: "owner/one"}, {GitHubID: 2, RepositoryPath: "owner/two", ProjectID: "owner/two"}}}
	items := []favoritesapi.StarredRepository{
		{Repository: github.Repository{Visibility: "public", ID: 1, FullName: "owner/one"}, StarredAt: time.Now().Add(-time.Hour)},
		{Repository: github.Repository{Visibility: "public", ID: 2, FullName: "owner/two"}, StarredAt: time.Now()},
	}
	upstream := operationStars{list: func(context.Context, string) ([]favoritesapi.StarredRepository, error) { return items, nil }}
	service := New(store, upstream, noopProjectWriter{}, nil, &userlock.Locker{})
	if err := service.SyncUser(context.Background(), "alice"); err != nil {
		t.Fatal(err)
	}
	if store.findCalls.Load() != 1 || store.batchCalls.Load() != 1 || store.legacyCalls.Load() != 0 || len(store.items) != 2 {
		t.Fatalf("expected one resolution and one batch upsert, got find=%d batch=%d legacy=%d items=%d", store.findCalls.Load(), store.batchCalls.Load(), store.legacyCalls.Load(), len(store.items))
	}
}
