package removefavorite

import (
	"context"
	"errors"
	"testing"

	"gitdaily/api/internal/contexts/favorites/application/favoriteerr"
	"gitdaily/api/internal/contexts/favorites/application/githubstars"
	"gitdaily/api/internal/contexts/favorites/application/userlock"
)

type mutationStore struct {
	removed int
}

func (*mutationStore) GitHubPath(context.Context, string) (string, error) { return "current/repo", nil }
func (s *mutationStore) Remove(context.Context, string, string) error {
	s.removed++
	return nil
}

type upstreamStars struct {
	store  *mutationStore
	remove func(context.Context, string, string) error
}

func (s upstreamStars) Remove(ctx context.Context, user, path string) error {
	if user != "alice" || path != "current/repo" {
		return errors.New("incorrect upstream target")
	}
	if s.store.removed != 0 {
		return errors.New("local write preceded upstream success")
	}
	return s.remove(ctx, user, path)
}

func TestExecuteUpdatesOnlyAfterGitHubSuccess(t *testing.T) {
	for _, upstreamErr := range []error{nil, githubstars.ErrNotConnected, errors.New("upstream unavailable")} {
		store := &mutationStore{}
		useCase := New(store, upstreamStars{store: store, remove: func(context.Context, string, string) error { return upstreamErr }}, &userlock.Locker{})
		err := useCase.Execute(context.Background(), "alice", "stable/repo")
		wantErr := upstreamErr
		if errors.Is(upstreamErr, githubstars.ErrNotConnected) {
			wantErr = favoriteerr.ErrGitHubNotConnected
		}
		if !errors.Is(err, wantErr) {
			t.Fatal(err, wantErr)
		}
		wantWrites := 0
		if upstreamErr == nil {
			wantWrites = 1
		}
		if store.removed != wantWrites {
			t.Fatal("unexpected local writes", store.removed)
		}
	}
}

func TestExecuteRequiresConnectedStars(t *testing.T) {
	useCase := New(&mutationStore{}, nil, &userlock.Locker{})
	if err := useCase.Execute(context.Background(), "alice", "stable/repo"); !errors.Is(err, favoriteerr.ErrGitHubNotConnected) {
		t.Fatal(err)
	}
}
