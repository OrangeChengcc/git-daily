package githubstars

import (
	"context"
	authapp "gitdaily/api/internal/contexts/auth/application/identity"
	"gitdaily/api/internal/contexts/favorites/adapters/outbound/github"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type concurrentTokens struct {
	authapp.TokenStore
	mu             sync.Mutex
	token          authapp.GitHubToken
	reads, readers int
	gate           chan struct{}
}

func (s *concurrentTokens) GetGitHubToken(context.Context, string) (authapp.GitHubToken, error) {
	s.mu.Lock()
	s.reads++
	reads := s.reads
	token := s.token
	if reads == s.readers {
		close(s.gate)
	}
	s.mu.Unlock()
	// All callers first see the same expired token, exercising late arrivals
	// even if the first refresh has already completed before their Do call.
	if reads <= s.readers {
		<-s.gate
	}
	return token, nil
}

func (s *concurrentTokens) SaveGitHubToken(_ context.Context, _ string, token authapp.GitHubToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
	return nil
}

func (s *concurrentTokens) UpdateGitHubToken(_ context.Context, _ string, update func(authapp.GitHubToken) (authapp.GitHubToken, error)) (authapp.GitHubToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, err := update(s.token)
	if err != nil {
		return authapp.GitHubToken{}, err
	}
	s.token = token
	return token, nil
}

type countedRefresher struct{ calls atomic.Int32 }

func (r *countedRefresher) RefreshToken(context.Context, string) (authapp.GitHubToken, error) {
	r.calls.Add(1)
	return authapp.GitHubToken{AccessToken: "rotated", RefreshToken: "rotated-refresh", AccessTokenExpiresAt: ptr(time.Now().Add(time.Hour))}, nil
}

func TestConcurrentStatusAndWriteShareTokenRefresh(t *testing.T) {
	t.Run("one-instance", func(t *testing.T) { testConcurrentRefresh(t, 1) })
	t.Run("independent-instances", func(t *testing.T) { testConcurrentRefresh(t, 4) })
}

func testConcurrentRefresh(t *testing.T, instances int) {
	t.Helper()
	const count = 24
	store := &concurrentTokens{readers: count, gate: make(chan struct{}), token: authapp.GitHubToken{AccessToken: "expired", RefreshToken: "refresh", AccessTokenExpiresAt: ptr(time.Now().Add(-time.Hour)), Scopes: []string{"public_repo"}}}
	refresher := &countedRefresher{}
	client, _ := github.NewStarClient("https://unused.invalid", "")
	services := make([]*Service, instances)
	for i := range services {
		services[i] = New(store, refresher, client)
	}
	var readers sync.WaitGroup
	for i := range count {
		readers.Go(func() {
			token, err := services[i%instances].token(context.Background(), "same-user", i%2 == 0)
			if err != nil || token != "rotated" {
				t.Errorf("token was not shared: %v", err)
			}
		})
	}
	readers.Wait()
	if refresher.calls.Load() != 1 {
		t.Fatalf("refreshes=%d", refresher.calls.Load())
	}
}
