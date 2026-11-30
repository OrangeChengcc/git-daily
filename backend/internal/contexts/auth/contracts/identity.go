// Package identityapi exposes the current user and account connection errors.
package identityapi

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound                      = errors.New("authentication record not found")
	ErrNotConnected                  = errors.New("GitHub account is not connected")
	ErrGitHubReauthorizationRequired = errors.New("GitHub refresh authorization is no longer valid")
)

type User struct {
	ID                 string
	RegistrationNumber int64
	GitHubID           int64
	GitHubLogin        string
	DisplayName        *string
	AvatarURL          *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	LastLoginAt        time.Time
}

type GitHubToken struct {
	AccessToken           string
	RefreshToken          string
	AccessTokenExpiresAt  *time.Time
	RefreshTokenExpiresAt *time.Time
	Scopes                []string
}

func (t GitHubToken) HasScope(wanted string) bool {
	for _, scope := range t.Scopes {
		if scope == wanted {
			return true
		}
	}
	return false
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
