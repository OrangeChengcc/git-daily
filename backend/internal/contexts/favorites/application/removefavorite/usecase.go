package removefavorite

import (
	"context"
	"errors"

	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	"gitdaily/api/internal/contexts/favorites/application/favoriteerr"
	"gitdaily/api/internal/contexts/favorites/application/userlock"
)

type Store interface {
	GitHubPath(context.Context, string) (string, error)
	Remove(context.Context, string, string) error
}

type Stars interface {
	Remove(context.Context, string, string) error
}

type UseCase struct {
	store  Store
	stars  Stars
	locker *userlock.Locker
}

func New(store Store, stars Stars, locker *userlock.Locker) *UseCase {
	return &UseCase{store: store, stars: stars, locker: locker}
}

func (u *UseCase) Execute(ctx context.Context, userID, projectID string) error {
	unlock, err := u.locker.Lock(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()
	if u.stars == nil {
		return favoriteerr.ErrGitHubNotConnected
	}
	path, err := u.store.GitHubPath(ctx, projectID)
	if err != nil {
		return err
	}
	if err := u.stars.Remove(ctx, userID, path); err != nil {
		if errors.Is(err, identityapi.ErrNotConnected) {
			return favoriteerr.ErrGitHubNotConnected
		}
		return err
	}
	return u.store.Remove(ctx, userID, projectID)
}
