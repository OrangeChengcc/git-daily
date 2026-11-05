package auth

import (
	"time"
)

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

type AuthResponse struct {
	User         *User `json:"user"`
	LoginEnabled bool  `json:"loginEnabled"`
}
