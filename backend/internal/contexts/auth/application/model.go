package application

import (
	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	"time"
)

type User = identityapi.User
type GitHubToken = identityapi.GitHubToken

type Profile struct {
	ID        int64
	Login     string
	Name      *string
	AvatarURL *string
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
