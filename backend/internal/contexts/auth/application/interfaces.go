package application

import (
	"context"
	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	"time"
)

type Users interface {
	Upsert(context.Context, Profile) (User, error)
	Get(context.Context, string) (User, error)
}

type Store interface {
	AllowLogin(context.Context, string, string) (time.Duration, error)
	SaveFlow(context.Context, string, string, Flow) error
	ConsumeFlow(context.Context, string, string) (Flow, error)
	SaveSession(context.Context, string, Session, time.Duration) error
	// ReplaceSession saves the new session and revokes the previous one atomically.
	// A failed write must leave the previous session intact.
	ReplaceSession(context.Context, string, string, Session, time.Duration) error
	GetSession(context.Context, string) (Session, error)
	DeleteSession(context.Context, string) error
}

type OAuth interface {
	AuthorizationURL(state, challenge string) string
	Authenticate(context.Context, string, string) (Profile, error)
}

type TokenOAuth interface {
	AuthenticateWithToken(context.Context, string, string) (Profile, GitHubToken, error)
}

type TokenRefresher = identityapi.TokenRefresher
type TokenStore = identityapi.TokenStore
