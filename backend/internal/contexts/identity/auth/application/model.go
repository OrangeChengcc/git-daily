package application

import (
	identityapi "gitdaily/api/internal/contexts/identity/api"
	"time"
)

type User = identityapi.User

type Profile struct {
	ID        int64
	Login     string
	Name      *string
	AvatarURL *string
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
	Verifier string
	ReturnTo string
}

type Session struct {
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type LoginStart struct {
	BrowserToken     string
	AuthorizationURL string
}

type CompleteLoginInput struct {
	State           string
	BrowserToken    string
	Code            string
	Denied          bool
	PreviousSession string
}

type LoginResult struct {
	FlowConsumed bool
	SessionToken string
	ReturnTo     string
}
