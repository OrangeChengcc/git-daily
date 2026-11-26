package application

import (
	"context"
	"errors"
	"gitdaily/api/internal/adapters/outbound/github"
	starsapp "gitdaily/api/internal/contexts/identity/stars/application"
	"sync/atomic"
	"testing"
	"time"
)

type mutationStore struct {
	SyncStore
	added, removed atomic.Int32
}

func (*mutationStore) GitHubPath(context.Context, string) (string, error)     { return "current/repo", nil }
func (s *mutationStore) Add(context.Context, string, string) error            { s.added.Add(1); return nil }
func (s *mutationStore) Remove(context.Context, string, string) error         { s.removed.Add(1); return nil }
func (*mutationStore) RemoveMissing(context.Context, string, time.Time) error { return nil }

type operationStars struct {
	StarOperations
	write func(context.Context, string, string) error
	list  func(context.Context, string) ([]github.StarredRepository, error)
}

type batchMutationStore struct {
	mutationStore
	resolved    []ResolvedProject
	findCalls   atomic.Int32
	batchCalls  atomic.Int32
	legacyCalls atomic.Int32
	items       []SyncedFavorite
}

func (s *batchMutationStore) FindProjects(context.Context, []github.StarredRepository) ([]ResolvedProject, error) {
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

func (s operationStars) Add(ctx context.Context, user, path string) error {
	return s.write(ctx, user, path)
}
func (s operationStars) Remove(ctx context.Context, user, path string) error {
	return s.write(ctx, user, path)
}
func (s operationStars) List(ctx context.Context, user string) ([]github.StarredRepository, error) {
	return s.list(ctx, user)
}

func TestMutationsUpdateOnlyTargetAfterGitHubSuccess(t *testing.T) {
	for _, upstreamErr := range []error{nil, starsapp.ErrNotConnected, errors.New("upstream unavailable")} {
		store := &mutationStore{}
		upstream := operationStars{write: func(_ context.Context, user, path string) error {
			if user != "alice" || path != "current/repo" {
				t.Error("incorrect upstream target", user, path)
			}
			if store.added.Load() != 0 || store.removed.Load() != 0 {
				t.Error("local write preceded upstream success")
			}
			return upstreamErr
		}, list: func(context.Context, string) ([]github.StarredRepository, error) {
			t.Error("single-repository write must not list all stars")
			return nil, nil
		}}
		service := NewSyncService(store, upstream, nil, nil)
		addErr := service.Add(context.Background(), "alice", "stable/repo")
		// Reset between operations so the upstream ordering assertion applies to each.
		added := store.added.Swap(0)
		removeErr := service.Remove(context.Background(), "alice", "stable/repo")
		wantErr := upstreamErr
		if errors.Is(upstreamErr, starsapp.ErrNotConnected) {
			wantErr = ErrGitHubNotConnected
		}
		if !errors.Is(addErr, wantErr) || !errors.Is(removeErr, wantErr) {
			t.Fatal(addErr, removeErr, wantErr)
		}
		wantWrites := int32(0)
		if upstreamErr == nil {
			wantWrites = 1
		}
		if added != wantWrites || store.removed.Load() != wantWrites {
			t.Fatal("unexpected local writes", added, store.removed.Load())
		}
		if len(service.users) != 0 {
			t.Fatal("completed operation retained user lock")
		}
	}
}

func TestSyncIsolatesUsersAndSerializesTheirMutations(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	entered := make(chan string, 2)
	release := make(chan struct{})
	defer close(release)
	store := &mutationStore{}
	var writes atomic.Int32
	upstream := operationStars{list: func(ctx context.Context, user string) ([]github.StarredRepository, error) {
		entered <- user
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, nil
		}
	}, write: func(context.Context, string, string) error { writes.Add(1); return nil }}
	service := NewSyncService(store, upstream, nil, nil)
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
	if err := service.Add(waiting, "alice", "stable/repo"); !errors.Is(err, context.Canceled) {
		t.Fatal("lock wait ignored cancellation", err)
	}
	if writes.Load() != 0 || store.added.Load() != 0 {
		t.Fatal("write raced with full sync")
	}
	// Release both lists and confirm the waiting user entries are eventually freed.
	release <- struct{}{}
	release <- struct{}{}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Add(ctx, "alice", "stable/repo"); err != nil {
		t.Fatal(err)
	}
	if len(service.users) != 0 || writes.Load() != 1 {
		t.Fatal("lock entry leak or missing mutation")
	}
}

func TestSyncUsesBatchProjectResolutionAndFavoriteUpsert(t *testing.T) {
	store := &batchMutationStore{resolved: []ResolvedProject{{GitHubID: 1, RepositoryPath: "owner/one", ProjectID: "owner/one"}, {GitHubID: 2, RepositoryPath: "owner/two", ProjectID: "owner/two"}}}
	items := []github.StarredRepository{
		{Repository: github.Repository{Visibility: "public", ID: 1, FullName: "owner/one"}, StarredAt: time.Now().Add(-time.Hour)},
		{Repository: github.Repository{Visibility: "public", ID: 2, FullName: "owner/two"}, StarredAt: time.Now()},
	}
	upstream := operationStars{list: func(context.Context, string) ([]github.StarredRepository, error) { return items, nil }}
	service := NewSyncService(store, upstream, noopProjectWriter{}, nil)
	if err := service.SyncUser(context.Background(), "alice"); err != nil {
		t.Fatal(err)
	}
	if store.findCalls.Load() != 1 || store.batchCalls.Load() != 1 || store.legacyCalls.Load() != 0 || len(store.items) != 2 {
		t.Fatalf("expected one resolution and one batch upsert, got find=%d batch=%d legacy=%d items=%d", store.findCalls.Load(), store.batchCalls.Load(), store.legacyCalls.Load(), len(store.items))
	}
}

func TestUserLockWaitCanBeCanceled(t *testing.T) {
	service := NewSyncService(nil, nil, nil, nil)
	unlock, err := service.lockUser(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := service.lockUser(ctx, "alice"); done <- err }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled waiter remained blocked")
	}
	unlock()
	if len(service.users) != 0 {
		t.Fatal("canceled waiter retained lock entry")
	}
}
