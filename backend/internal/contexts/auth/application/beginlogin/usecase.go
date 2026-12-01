package beginlogin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"

	"gitdaily/api/internal/contexts/auth/application/identity"
)

type Store interface {
	SaveFlow(context.Context, string, string, identity.Flow) error
}

type OAuth interface {
	AuthorizationURL(state, challenge string) string
}

type UseCase struct {
	store Store
	oauth OAuth
}

func New(store Store, oauth OAuth) *UseCase {
	return &UseCase{store: store, oauth: oauth}
}

func (u *UseCase) Execute(ctx context.Context, returnTo string) (identity.LoginStart, error) {
	state, browser, verifier := identity.RandomToken(), identity.RandomToken(), identity.RandomToken()
	flow := identity.Flow{Verifier: verifier, ReturnTo: identity.SafeReturnTo(returnTo)}
	if err := u.store.SaveFlow(ctx, state, browser, flow); err != nil {
		return identity.LoginStart{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	return identity.LoginStart{BrowserToken: browser, AuthorizationURL: u.oauth.AuthorizationURL(state, base64.RawURLEncoding.EncodeToString(sum[:]))}, nil
}
