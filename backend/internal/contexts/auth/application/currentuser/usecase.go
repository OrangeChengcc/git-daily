package currentuser

import (
	"context"
	"errors"
	"time"

	"gitdaily/api/internal/contexts/auth/application/identity"
)

type Store interface {
	GetSession(context.Context, string) (identity.Session, error)
	DeleteSession(context.Context, string) error
}

type Users interface {
	Get(context.Context, string) (identity.User, error)
}

type UseCase struct {
	users Users
	store Store
}

func New(users Users, store Store) *UseCase {
	return &UseCase{users: users, store: store}
}

func (u *UseCase) Execute(ctx context.Context, token string) (identity.User, error) {
	if !identity.ValidToken(token) {
		return identity.User{}, identity.ErrNotFound
	}
	session, err := u.store.GetSession(ctx, token)
	if errors.Is(err, identity.ErrNotFound) || err == nil && !session.ExpiresAt.After(time.Now()) {
		return identity.User{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.User{}, err
	}
	user, err := u.users.Get(ctx, session.UserID)
	if errors.Is(err, identity.ErrNotFound) {
		if deleteErr := u.store.DeleteSession(ctx, token); deleteErr != nil {
			return identity.User{}, deleteErr
		}
	}
	return user, err
}
