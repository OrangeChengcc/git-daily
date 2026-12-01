package identity

import (
	"crypto/rand"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	identityapi "gitdaily/api/internal/contexts/auth/contracts"
)

const FlowTTL = 10 * time.Minute

var ErrNotFound = identityapi.ErrNotFound
var ErrGitHubReauthorizationRequired = identityapi.ErrGitHubReauthorizationRequired

type User = identityapi.User
type GitHubToken = identityapi.GitHubToken
type TokenStore = identityapi.TokenStore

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

// LoginError is a safe business failure category mapped to a redirect by the handler.
type LoginError struct{ Reason string }

func (e *LoginError) Error() string { return "login failed: " + e.Reason }

func RandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read terminates the process if secure randomness is unavailable.
	return base64.RawURLEncoding.EncodeToString(b)
}

func ValidToken(token string) bool {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(token) == 43 && len(decoded) == 32
}

func SafeReturnTo(value string) string {
	u, err := url.Parse(value)
	if err != nil || len(value) > 2048 || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") ||
		u.IsAbs() || u.Host != "" || strings.ContainsAny(u.Path, "\\\r\n") || strings.HasPrefix(u.Path, "//") ||
		strings.HasPrefix(u.Path, "/api/") || u.Path == "/login" {
		return "/"
	}
	return u.RequestURI()
}
