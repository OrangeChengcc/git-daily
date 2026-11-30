package app

import (
	"context"
	"errors"
	"gitdaily/api/internal/adapters/outbound/github"
	projectsdb "gitdaily/api/internal/contexts/catalog/projects/adapters/postgres"
	projectsapp "gitdaily/api/internal/contexts/catalog/projects/application"
	readmedb "gitdaily/api/internal/contexts/content/readme/adapters/postgres"
	"gitdaily/api/internal/contexts/content/readme/adapters/renderer"
	readmeapp "gitdaily/api/internal/contexts/content/readme/application"
	top100db "gitdaily/api/internal/contexts/discovery/top100/adapters/postgres"
	top100app "gitdaily/api/internal/contexts/discovery/top100/application"
	trendingdb "gitdaily/api/internal/contexts/discovery/trending/adapters/postgres"
	trendingapp "gitdaily/api/internal/contexts/discovery/trending/application"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type emptyPauseTestBoard struct{}

func (emptyPauseTestBoard) Load(context.Context) (top100app.Board, error) {
	return top100app.Board{}, top100app.ErrNotFound
}
func (emptyPauseTestBoard) Save(context.Context, top100app.Board) error {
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
	catalog := projectsdb.NewRepository(db)
	metadata := projectsapp.NewService(catalog, client, nil)
	readmes := readmeapp.NewService(readmedb.NewRepository(db), client, catalog, renderer.RenderHTML)
	official := trendingapp.NewOfficialTrendingService(trendingdb.NewRepository(db, catalog), client, nil, nil, nil, time.Hour)
	ranking := top100app.NewTop100Service(top100db.NewRepository(db, catalog), client, emptyPauseTestBoard{}, nil)
	configureGitHubPause(client, metadata, readmes, official, ranking)
	if err := metadata.SyncProject(ctx, "pause/repo", catalog.ClaimSyncProject); err == nil {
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
	if err := metadata.SyncProject(ctx, "pause/repo", catalog.ClaimSyncProject); err != nil {
		t.Fatal("recorded upstream error must not escape", err)
	}
	if calls.Load() != 2 {
		t.Fatal("fresh process inherited the old pause", calls.Load())
	}
}
