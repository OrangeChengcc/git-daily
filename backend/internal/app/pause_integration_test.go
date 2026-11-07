package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/testutil"
	"gitdaily/api/internal/top100"
	"gitdaily/api/internal/trending"
)

type emptyPauseTestBoard struct{}

func (emptyPauseTestBoard) Load(context.Context) (top100.Board, error) {
	return top100.Board{}, top100.ErrNotFound
}
func (emptyPauseTestBoard) Save(context.Context, top100.Board) error {
	return errors.New("unexpected board publication")
}

// Uses the production app wiring with isolated storage and a local GitHub
// endpoint: a limit in metadata must stop all other background consumers.
func TestGitHubPauseSharedAcrossAllBackgroundModules(t *testing.T) {
	ctx, db := testutil.Database(t)
	if err := db.Exec(`INSERT INTO projects(id,github_name) VALUES('pause/repo','repo')`).Error; err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusTooManyRequests)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(int(status.Load()))
	}))
	defer upstream.Close()
	client := github.NewClient(upstream.URL, "")
	catalog := projects.NewRepository(db)
	metadata := projects.NewService(catalog, client, nil)
	readmes := readme.NewService(readme.NewRepository(db), client, catalog)
	official := trending.NewOfficialTrendingService(trending.NewRepository(db, catalog), client, nil, nil, nil, time.Hour)
	ranking := top100.NewTop100Service(top100.NewRepository(db, catalog), client, emptyPauseTestBoard{}, nil)
	configureGitHubPause(client, metadata, readmes, official, ranking)
	if err := metadata.Sync(ctx); err == nil {
		t.Fatal("expected upstream rate limit")
	}
	if err := readmes.SyncReadmes(ctx); err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{func() error { return official.Sync(ctx) }, func() error { return ranking.Sync(ctx, true) }} {
		var limited *github.RateLimitError
		if err := run(); !errors.As(err, &limited) {
			t.Fatal("another module did not observe the shared pause", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("paused modules called GitHub", calls.Load())
	}
	var failed int64
	if err := db.Raw(`SELECT count(*) FROM project_tasks WHERE failure_count>0 OR status='processing'`).Scan(&failed).Error; err != nil || failed != 0 {
		t.Fatal("rate limit changed task failures or retained leases", failed, err)
	}
	// Recreating process state forgets the pause, independently of task storage.
	configureGitHubPause(client, metadata, readmes, official, ranking)
	status.Store(http.StatusInternalServerError)
	if err := metadata.Sync(ctx); err == nil {
		t.Fatal("expected ordinary upstream error")
	}
	if calls.Load() != 2 {
		t.Fatal("fresh process inherited the old pause", calls.Load())
	}
}
