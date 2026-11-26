package application

import (
	"context"
	"errors"
	"gitdaily/api/internal/adapters/outbound/github"
	authapp "gitdaily/api/internal/contexts/identity/auth/application"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type tokenStore struct {
	token authapp.GitHubToken
	saved authapp.GitHubToken
}

func (s *tokenStore) SaveGitHubToken(_ context.Context, _ string, token authapp.GitHubToken) error {
	s.saved = token
	s.token = token
	return nil
}

func (s *tokenStore) GetGitHubToken(_ context.Context, _ string) (authapp.GitHubToken, error) {
	return s.token, nil
}

func (s *tokenStore) UpdateGitHubToken(ctx context.Context, id string, update func(authapp.GitHubToken) (authapp.GitHubToken, error)) (authapp.GitHubToken, error) {
	token, err := update(s.token)
	if err != nil {
		return authapp.GitHubToken{}, err
	}
	return token, s.SaveGitHubToken(ctx, id, token)
}

func (s *tokenStore) RevokeGitHubToken(context.Context, string) error { return nil }
func (s *tokenStore) ListGitHubTokenUserIDs(context.Context) ([]string, error) {
	return []string{"user"}, nil
}

type tokenRefresher struct{}

type failingRefresher struct{ err error }

func (r failingRefresher) RefreshToken(context.Context, string) (authapp.GitHubToken, error) {
	return authapp.GitHubToken{}, r.err
}

func TestStatusRefreshDistinguishesRevocationFromOutage(t *testing.T) {
	client, err := github.NewStarClient("https://unreachable.invalid", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		err          error
		disconnected bool
	}{
		{authapp.ErrGitHubReauthorizationRequired, true},
		{errors.New("temporary outage"), false},
	} {
		store := &tokenStore{token: authapp.GitHubToken{AccessToken: "expired", RefreshToken: "refresh", AccessTokenExpiresAt: ptr(time.Now().Add(-time.Hour))}}
		service := NewService(store, failingRefresher{test.err}, client)
		_, err := service.IsStarred(context.Background(), "user", "owner/repo")
		if err == nil || errors.Is(err, ErrNotConnected) != test.disconnected {
			t.Fatal("wrong refresh classification", err)
		}
	}
}

func (tokenRefresher) RefreshToken(context.Context, string) (authapp.GitHubToken, error) {
	return authapp.GitHubToken{AccessToken: "new-token", AccessTokenExpiresAt: ptr(time.Now().Add(time.Hour))}, nil
}

func ptr(value time.Time) *time.Time { return &value }

func TestServiceRejectsWriteWithoutPublicRepo(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()
	client, err := github.NewStarClient(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(&tokenStore{token: authapp.GitHubToken{AccessToken: "app-token"}}, nil, client)
	if err := service.Add(context.Background(), "user", "octocat/Hello-World"); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("error = %v", err)
	}
	if called {
		t.Fatal("GitHub was called with a token lacking public_repo")
	}
}

func TestServiceRefreshesAndWritesWithRotatedToken(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	store := &tokenStore{token: authapp.GitHubToken{AccessToken: "old-token", RefreshToken: "refresh", AccessTokenExpiresAt: ptr(time.Now().Add(-time.Minute)), Scopes: []string{"public_repo"}}}
	client, err := github.NewStarClient(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(store, tokenRefresher{}, client)
	if err := service.Add(context.Background(), "user", "octocat/Hello-World"); err != nil {
		t.Fatal(err)
	}
	if authorization != "Bearer new-token" || store.saved.AccessToken != "new-token" || len(store.saved.Scopes) != 1 || store.saved.Scopes[0] != "public_repo" {
		t.Fatalf("rotated token was not persisted safely: auth=%q saved=%#v", authorization, store.saved)
	}
}
