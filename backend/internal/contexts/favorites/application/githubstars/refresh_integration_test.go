package githubstars

import (
	"context"
	authdb "gitdaily/api/internal/contexts/auth/adapters/outbound/postgres"
	authapp "gitdaily/api/internal/contexts/auth/application/identity"
	"gitdaily/api/internal/contexts/favorites/adapters/outbound/github"
	"gitdaily/api/internal/testutil"
	"sync"
	"testing"
	"time"
)

// Each instance has its own repository and singleflight group. The initial
// reads are synchronized so both instances attempt to refresh the expired token.
type expiredReadBarrier struct {
	authapp.TokenStore
	ready *sync.WaitGroup
}

func (s expiredReadBarrier) GetGitHubToken(ctx context.Context, id string) (authapp.GitHubToken, error) {
	token, err := s.TokenStore.GetGitHubToken(ctx, id)
	s.ready.Done()
	s.ready.Wait()
	return token, err
}

func TestPostgresRefreshAcrossInstancesIntegration(t *testing.T) {
	_, database := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	user, err := authdb.NewRepository(database).Upsert(ctx, authapp.Profile{ID: 123, Login: "refresh-test"})
	if err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	first, err := authdb.NewTokenRepository(database, key[:])
	if err != nil {
		t.Fatal(err)
	}
	second, err := authdb.NewTokenRepository(database, key[:])
	if err != nil {
		t.Fatal(err)
	}
	if err := first.SaveGitHubToken(ctx, user.ID, authapp.GitHubToken{
		AccessToken: "expired", RefreshToken: "refresh", Scopes: []string{"public_repo"},
		AccessTokenExpiresAt: ptr(time.Now().Add(-time.Hour)),
	}); err != nil {
		t.Fatal(err)
	}
	refresher := &countedRefresher{}
	client, err := github.NewStarClient("https://unused.invalid", "")
	if err != nil {
		t.Fatal(err)
	}
	var ready, done sync.WaitGroup
	ready.Add(2)
	for _, repository := range []*authdb.TokenRepository{first, second} {
		service := New(expiredReadBarrier{TokenStore: repository, ready: &ready}, refresher, client)
		done.Go(func() {
			token, err := service.token(ctx, user.ID, true)
			if err != nil || token != "rotated" {
				t.Errorf("instance did not use the persisted rotated token: %v", err)
			}
		})
	}
	done.Wait()
	if refresher.calls.Load() != 1 {
		t.Fatalf("separate instances refreshed the same token %d times", refresher.calls.Load())
	}
	saved, err := second.GetGitHubToken(ctx, user.ID)
	if err != nil || saved.AccessToken != "rotated" || saved.RefreshToken != "rotated-refresh" || !saved.HasScope("public_repo") {
		t.Fatal("rotated credentials or scopes were not persisted", err)
	}
}
