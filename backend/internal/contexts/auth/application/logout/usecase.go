package logout

import (
	"context"

	"gitdaily/api/internal/contexts/auth/application/identity"
)

type Store interface {
	DeleteSession(context.Context, string) error
}

type UseCase struct{ store Store }

func New(store Store) *UseCase {
	return &UseCase{store: store}
}

func (u *UseCase) Execute(ctx context.Context, token string) error {
	if !identity.ValidToken(token) {
		return nil
	}
	return u.store.DeleteSession(ctx, token)
}
