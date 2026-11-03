package auth

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("authentication record not found")
var ErrGitHubReauthorizationRequired = errors.New("GitHub refresh authorization is no longer valid")

type User struct {
	ID                 string    `json:"id"`
	RegistrationNumber int64     `json:"registrationNumber"`
	GitHubID           int64     `json:"githubId"`
	GitHubLogin        string    `json:"githubLogin"`
	DisplayName        *string   `json:"displayName"`
	AvatarURL          *string   `json:"avatarUrl"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
	LastLoginAt        time.Time `json:"lastLoginAt"`
}

type Profile struct {
	ID        int64   `json:"id"`
	Login     string  `json:"login"`
	Name      *string `json:"name"`
	AvatarURL *string `json:"avatar_url"`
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

type Flow struct {
	Verifier string `json:"verifier"`
	ReturnTo string `json:"returnTo"`
}

type Session struct {
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type Users interface {
	Upsert(context.Context, Profile) (User, error)
	Get(context.Context, string) (User, error)
}

type Store interface {
	AllowLogin(context.Context, string, string) (time.Duration, error)
	SaveFlow(context.Context, string, string, Flow) error
	ConsumeFlow(context.Context, string, string) (Flow, error)
	SaveSession(context.Context, string, Session, time.Duration) error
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
	RevokeGitHubToken(context.Context, string) error
	ListGitHubTokenUserIDs(context.Context) ([]string, error)
}
