// Package githubstars owns all GitHub user-Star operations. Callers provide a user
// ID and repository path and never receive or manipulate GitHub tokens.
package githubstars

import (
	"context"
	"errors"
	authapi "gitdaily/api/internal/contexts/auth/contracts"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"time"

	"golang.org/x/sync/singleflight"
)

type Service struct {
	tokens    authapi.TokenStore
	refresher authapi.TokenRefresher
	client    Client
	refreshes singleflight.Group
}

func New(tokens authapi.TokenStore, refresher authapi.TokenRefresher, client Client) *Service {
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

func (s *Service) IsStarred(ctx context.Context, userID, repository string) (bool, error) {
	token, err := s.token(ctx, userID, false)
	if err != nil {
		return false, err
	}
	starred, err := s.client.IsStarred(ctx, token, repository)
	if err != nil {
		return false, s.handleError(ctx, userID, err)
	}
	return starred, nil
}

func (s *Service) List(ctx context.Context, userID string) ([]favoritesapi.StarredRepository, error) {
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
		if errors.Is(err, authapi.ErrNotFound) {
			return "", ErrNotConnected
		}
		return "", err
	}
	if token.AccessTokenExpiresAt != nil && time.Now().Add(time.Minute).After(*token.AccessTokenExpiresAt) {
		// Coalesce local callers; the token store serializes refreshes across instances.
		result, err, _ := s.refreshes.Do(userID, func() (any, error) { return s.refreshToken(ctx, userID) })
		if err != nil {
			return "", err
		}
		token = result.(authapi.GitHubToken)
	}
	if requireWrite && !hasScope(token.Scopes, "public_repo") {
		return "", ErrNotConnected
	}
	return token.AccessToken, nil
}

func (s *Service) refreshToken(ctx context.Context, userID string) (authapi.GitHubToken, error) {
	token, err := s.tokens.UpdateGitHubToken(ctx, userID, func(token authapi.GitHubToken) (authapi.GitHubToken, error) {
		// Recheck under the shared lock: another instance may have refreshed.
		if token.AccessTokenExpiresAt == nil || time.Now().Add(time.Minute).Before(*token.AccessTokenExpiresAt) {
			return token, nil
		}
		if token.RefreshToken == "" || s.refresher == nil || (token.RefreshTokenExpiresAt != nil && !token.RefreshTokenExpiresAt.After(time.Now())) {
			return authapi.GitHubToken{}, ErrNotConnected
		}
		refreshed, err := s.refresher.RefreshToken(ctx, token.RefreshToken)
		if errors.Is(err, authapi.ErrGitHubReauthorizationRequired) {
			return authapi.GitHubToken{}, ErrNotConnected
		}
		if err != nil {
			return authapi.GitHubToken{}, err
		}
		if refreshed.RefreshToken == "" {
			refreshed.RefreshToken = token.RefreshToken
		}
		if len(refreshed.Scopes) == 0 {
			refreshed.Scopes = token.Scopes
		}
		return refreshed, nil
	})
	if errors.Is(err, authapi.ErrNotFound) {
		return authapi.GitHubToken{}, ErrNotConnected
	}
	return token, err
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
	var authorization favoritesapi.AuthorizationError
	if errors.As(err, &authorization) {
		_ = s.tokens.RevokeGitHubToken(ctx, userID)
		return ErrNotConnected
	}
	return err
}
