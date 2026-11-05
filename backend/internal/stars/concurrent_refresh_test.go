package stars

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/github"
)

type concurrentTokens struct {
	auth.TokenStore
	mu             sync.Mutex
	token          auth.GitHubToken
	reads, readers int
	gate           chan struct{}
}

func (s *concurrentTokens) GetGitHubToken(context.Context, string) (auth.GitHubToken, error) {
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

func (s *concurrentTokens) SaveGitHubToken(_ context.Context, _ string, token auth.GitHubToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
	return nil
}

type countedRefresher struct{ calls atomic.Int32 }

func (r *countedRefresher) RefreshToken(context.Context, string) (auth.GitHubToken, error) {
	r.calls.Add(1)
	return auth.GitHubToken{AccessToken: "rotated", RefreshToken: "rotated-refresh", AccessTokenExpiresAt: ptr(time.Now().Add(time.Hour))}, nil
}

func TestConcurrentStatusAndWriteShareTokenRefresh(t *testing.T) {
	const count = 24
	store := &concurrentTokens{readers: count, gate: make(chan struct{}), token: auth.GitHubToken{AccessToken: "expired", RefreshToken: "refresh", AccessTokenExpiresAt: ptr(time.Now().Add(-time.Hour)), Scopes: []string{"public_repo"}}}
	refresher := &countedRefresher{}
	client, _ := github.NewStarClient("https://unused.invalid", "")
	service := NewService(store, refresher, client)
	var readers sync.WaitGroup
	for i := range count {
		readers.Go(func() {
			token, err := service.token(context.Background(), "same-user", i%2 == 0)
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
