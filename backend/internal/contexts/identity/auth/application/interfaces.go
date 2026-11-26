package application

import (
	"context"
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

type TokenRefresher interface {
	RefreshToken(context.Context, string) (GitHubToken, error)
}

type TokenStore interface {
	SaveGitHubToken(context.Context, string, GitHubToken) error
	GetGitHubToken(context.Context, string) (GitHubToken, error)
	// UpdateGitHubToken serializes read/update/save for one user across instances.
	// The callback receives the latest token while its database row is locked.
	UpdateGitHubToken(context.Context, string, func(GitHubToken) (GitHubToken, error)) (GitHubToken, error)
	RevokeGitHubToken(context.Context, string) error
	ListGitHubTokenUserIDs(context.Context) ([]string, error)
}
