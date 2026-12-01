package completelogin

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gitdaily/api/internal/contexts/auth/application/identity"
)

type Store interface {
	ConsumeFlow(context.Context, string, string) (identity.Flow, error)
	ReplaceSession(context.Context, string, string, identity.Session, time.Duration) error
}

type Users interface {
	Upsert(context.Context, identity.Profile) (identity.User, error)
}

type OAuth interface {
	Authenticate(context.Context, string, string) (identity.Profile, error)
}

type TokenOAuth interface {
	AuthenticateWithToken(context.Context, string, string) (identity.Profile, identity.GitHubToken, error)
}

type UseCase struct {
	users      Users
	store      Store
	oauth      OAuth
	tokens     identity.TokenStore
	sessionTTL time.Duration
}

func New(users Users, store Store, oauth OAuth, tokens identity.TokenStore, sessionTTL time.Duration) *UseCase {
	return &UseCase{users: users, store: store, oauth: oauth, tokens: tokens, sessionTTL: sessionTTL}
}

func (u *UseCase) Execute(ctx context.Context, input identity.CompleteLoginInput) (identity.LoginResult, error) {
	result := identity.LoginResult{}
	fail := func(reason string) (identity.LoginResult, error) {
		return result, &identity.LoginError{Reason: reason}
	}
	if !identity.ValidToken(input.State) || !identity.ValidToken(input.BrowserToken) {
		return fail("expired")
	}
	flow, err := u.store.ConsumeFlow(ctx, input.State, input.BrowserToken)
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			return fail("expired")
		}
		return fail("unavailable")
	}
	result.FlowConsumed = true
	if input.Denied {
		return fail("denied")
	}
	if input.Code == "" || len(input.Code) > 512 {
		return fail("expired")
	}
	profile, tokenSet, err := u.authenticate(ctx, input.Code, flow.Verifier)
	if err != nil {
		var failure *identity.OAuthFailure
		if errors.As(err, &failure) {
			slog.Warn("GitHub login failed", "stage", failure.Stage, "reason", failure.Reason, "upstream_status", failure.Status)
			if failure.Reason == "missing_public_repo" {
				return fail("scope")
			}
			if failure.Reason == "timeout" || failure.Reason == "network_error" {
				return fail("github_network")
			}
		} else {
			slog.Warn("GitHub login failed", "reason", "authentication_failed")
		}
		return fail("github")
	}
	user, err := u.users.Upsert(ctx, profile)
	if err != nil {
		return fail("unavailable")
	}
	if u.tokens != nil {
		if err := u.tokens.SaveGitHubToken(ctx, user.ID, tokenSet); err != nil {
			return fail("unavailable")
		}
	}
	token := identity.RandomToken()
	now := time.Now().UTC()
	session := identity.Session{UserID: user.ID, CreatedAt: now, ExpiresAt: now.Add(u.sessionTTL)}
	if err := u.store.ReplaceSession(ctx, input.PreviousSession, token, session, u.sessionTTL); err != nil {
		return fail("unavailable")
	}
	result.SessionToken = token
	result.ReturnTo = identity.SafeReturnTo(flow.ReturnTo)
	return result, nil
}

func (u *UseCase) authenticate(ctx context.Context, code, verifier string) (identity.Profile, identity.GitHubToken, error) {
	if oauth, ok := u.oauth.(TokenOAuth); ok {
		return oauth.AuthenticateWithToken(ctx, code, verifier)
	}
	profile, err := u.oauth.Authenticate(ctx, code, verifier)
	return profile, identity.GitHubToken{}, err
}
