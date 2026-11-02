// Package stars owns all GitHub user-Star operations. Callers provide a user
// ID and repository path and never receive or manipulate GitHub tokens.
package stars

import (
	"context"
	"errors"
	"sync"
	"time"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/github"
)

var ErrNotConnected = errors.New("GitHub account is not connected")

type Service struct {
	tokens    auth.TokenStore
	refresher auth.TokenRefresher
	client    *github.StarClient
	mu        sync.Mutex
}

func NewService(tokens auth.TokenStore, refresher auth.TokenRefresher, client *github.StarClient) *Service {
	return &Service{tokens: tokens, refresher: refresher, client: client}
}

func (s *Service) Add(ctx context.Context, userID, repository string) error {
	token, err := s.token(ctx, userID, true)
	if err != nil {
		return err
	}
	if err := s.client.Star(ctx, token, repository); err != nil {
		return s.handleError(ctx, userID, err)
	}
	return nil
}

func (s *Service) Remove(ctx context.Context, userID, repository string) error {
	token, err := s.token(ctx, userID, true)
	if err != nil {
		return err
	}
	if err := s.client.Unstar(ctx, token, repository); err != nil {
		return s.handleError(ctx, userID, err)
	}
	return nil
}

func (s *Service) List(ctx context.Context, userID string) ([]github.StarredRepository, error) {
	token, err := s.token(ctx, userID, false)
	if err != nil {
		return nil, err
	}
	items, err := s.client.ListStarred(ctx, token)
	if err != nil {
		return nil, s.handleError(ctx, userID, err)
	}
	return items, nil
}

func (s *Service) UserIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.tokens == nil {
		return nil, ErrNotConnected
	}
	return s.tokens.ListGitHubTokenUserIDs(ctx)
}

func (s *Service) token(ctx context.Context, userID string, requireWrite bool) (string, error) {
	if s == nil || s.tokens == nil || s.client == nil {
		return "", ErrNotConnected
	}
	token, err := s.tokens.GetGitHubToken(ctx, userID)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			return "", ErrNotConnected
		}
		return "", err
	}
	if token.AccessTokenExpiresAt != nil && time.Now().Add(time.Minute).After(*token.AccessTokenExpiresAt) {
		if token.RefreshToken == "" || s.refresher == nil {
			return "", ErrNotConnected
		}
		refreshed, refreshErr := s.refresher.RefreshToken(ctx, token.RefreshToken)
		if refreshErr != nil {
			return "", refreshErr
		}
		if refreshed.RefreshToken == "" {
			refreshed.RefreshToken = token.RefreshToken
		}
		if len(refreshed.Scopes) == 0 {
			refreshed.Scopes = token.Scopes
		}
		if err := s.tokens.SaveGitHubToken(ctx, userID, refreshed); err != nil {
			return "", err
		}
		token = refreshed
	}
	if requireWrite && !hasScope(token.Scopes, "public_repo") {
		return "", ErrNotConnected
	}
	return token.AccessToken, nil
}

func hasScope(scopes []string, wanted string) bool {
	for _, scope := range scopes {
		if scope == wanted {
			return true
		}
	}
	return false
}

func (s *Service) handleError(ctx context.Context, userID string, err error) error {
	var authorization github.AuthorizationError
	if errors.As(err, &authorization) {
		_ = s.tokens.RevokeGitHubToken(ctx, userID)
		return ErrNotConnected
	}
	return err
}

func (s *Service) Lock() func() { s.mu.Lock(); return s.mu.Unlock }
