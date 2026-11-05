package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

// Service owns authentication workflows. It does not read HTTP requests or set cookies.
type Service struct {
	users      Users
	store      Store
	oauth      OAuth
	tokens     TokenStore
	sessionTTL time.Duration
}

func NewService(users Users, store Store, oauth OAuth, tokens TokenStore, sessionTTL time.Duration) *Service {
	return &Service{users: users, store: store, oauth: oauth, tokens: tokens, sessionTTL: sessionTTL}
}

func (s *Service) AllowLogin(ctx context.Context, bucket, identity string) (time.Duration, error) {
	return s.store.AllowLogin(ctx, bucket, identity)
}

func (s *Service) BeginLogin(ctx context.Context, returnTo string) (LoginStart, error) {
	state, browser, verifier := randomToken(), randomToken(), randomToken()
	flow := Flow{Verifier: verifier, ReturnTo: safeReturnTo(returnTo)}
	if err := s.store.SaveFlow(ctx, state, browser, flow); err != nil {
		return LoginStart{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	return LoginStart{BrowserToken: browser, AuthorizationURL: s.oauth.AuthorizationURL(state, base64.RawURLEncoding.EncodeToString(sum[:]))}, nil
}

func (s *Service) CompleteLogin(ctx context.Context, input CompleteLoginInput) (LoginResult, error) {
	result := LoginResult{}
	fail := func(reason string) (LoginResult, error) { return result, &LoginError{Reason: reason} }
	if !validToken(input.State) || !validToken(input.BrowserToken) {
		return fail("expired")
	}
	flow, err := s.store.ConsumeFlow(ctx, input.State, input.BrowserToken)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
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
	profile, tokenSet, err := s.authenticate(ctx, input.Code, flow.Verifier)
	if err != nil {
		var failure *githubAuthError
		if errors.As(err, &failure) {
			slog.Warn("GitHub login failed", "stage", failure.stage, "reason", failure.reason, "upstream_status", failure.status)
			if failure.reason == "missing_public_repo" {
				return fail("scope")
			}
			if failure.reason == "timeout" || failure.reason == "network_error" {
				return fail("github_network")
			}
		} else {
			slog.Warn("GitHub login failed", "reason", "authentication_failed")
		}
		return fail("github")
	}
	user, err := s.users.Upsert(ctx, profile)
	if err != nil {
		return fail("unavailable")
	}
	if s.tokens != nil {
		if err := s.tokens.SaveGitHubToken(ctx, user.ID, tokenSet); err != nil {
			return fail("unavailable")
		}
	}
	// Replace the old session only after GitHub authorization and persistence succeed.
	if err := s.Logout(ctx, input.PreviousSession); err != nil {
		return fail("unavailable")
	}
	token := randomToken()
	now := time.Now().UTC()
	session := Session{UserID: user.ID, CreatedAt: now, ExpiresAt: now.Add(s.sessionTTL)}
	if err := s.store.SaveSession(ctx, token, session, s.sessionTTL); err != nil {
		return fail("unavailable")
	}
	result.SessionToken = token
	result.ReturnTo = safeReturnTo(flow.ReturnTo)
	return result, nil
}

func (s *Service) authenticate(ctx context.Context, code, verifier string) (Profile, GitHubToken, error) {
	if oauth, ok := s.oauth.(TokenOAuth); ok {
		return oauth.AuthenticateWithToken(ctx, code, verifier)
	}
	profile, err := s.oauth.Authenticate(ctx, code, verifier)
	return profile, GitHubToken{}, err
}

func (s *Service) CurrentUser(ctx context.Context, token string) (User, error) {
	if !validToken(token) {
		return User{}, ErrNotFound
	}
	session, err := s.store.GetSession(ctx, token)
	if errors.Is(err, ErrNotFound) || err == nil && !session.ExpiresAt.After(time.Now()) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	user, err := s.users.Get(ctx, session.UserID)
	if errors.Is(err, ErrNotFound) {
		if deleteErr := s.store.DeleteSession(ctx, token); deleteErr != nil {
			return User{}, deleteErr
		}
	}
	return user, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if !validToken(token) {
		return nil
	}
	return s.store.DeleteSession(ctx, token)
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read terminates the process if secure randomness is unavailable.
	return base64.RawURLEncoding.EncodeToString(b)
}

func validToken(token string) bool {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(token) == 43 && len(decoded) == 32
}

func safeReturnTo(value string) string {
	u, err := url.Parse(value)
	if err != nil || len(value) > 2048 || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") ||
		u.IsAbs() || u.Host != "" || strings.ContainsAny(u.Path, "\\\r\n") || strings.HasPrefix(u.Path, "//") ||
		strings.HasPrefix(u.Path, "/api/") || u.Path == "/login" {
		return "/"
	}
	return u.RequestURI()
}
