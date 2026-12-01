package app

import (
	"context"
	"errors"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	"gitdaily/api/internal/contexts/catalog/application/syncproject"
	top100db "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/top100"
	trendingdb "gitdaily/api/internal/contexts/discovery/adapters/outbound/postgres/trending"
	"gitdaily/api/internal/contexts/discovery/application/listtop100"
	"gitdaily/api/internal/contexts/discovery/application/listtrending"
	"gitdaily/api/internal/contexts/discovery/application/synctop100"
	"gitdaily/api/internal/contexts/discovery/application/synctrending"
	readmedb "gitdaily/api/internal/contexts/readme/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/readme/adapters/outbound/renderer"
	"gitdaily/api/internal/contexts/readme/application/syncreadmes"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type emptyPauseTestBoard struct{}

func (emptyPauseTestBoard) Load(context.Context) (listtop100.Board, error) {
	return listtop100.Board{}, listtop100.ErrNotFound
}
func (emptyPauseTestBoard) Save(context.Context, listtop100.Board) error {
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
	client := githubapi.NewClient(upstream.URL, "")
	catalog := projectsdb.NewRepository(db, projecttasksdb.NewStore)
	importer := importproject.New(catalog)
	metadata := syncproject.New(catalog, client, nil)
	readmes := syncreadmes.New(readmedb.NewRepository(db, renderer.New(), projecttasksdb.NewStore), client)
	trendingRepository := trendingdb.NewRepository(db, catalog)
	official := synctrending.New(listtrending.New(trendingRepository, nil, time.Hour), trendingRepository, importer, client, nil, nil, nil)
	ranking := synctop100.New(top100db.NewRepository(db, catalog), importer, client, emptyPauseTestBoard{}, nil)
	configureGitHubPause(client, metadata, readmes, official, ranking)
	if err := metadata.Execute(ctx, "pause/repo", catalog.ClaimSyncProject); err == nil {
		t.Fatal("expected upstream rate limit")
	}
	if err := readmes.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{func() error { return official.Sync(ctx) }, func() error { return ranking.Sync(ctx, true) }} {
		var limited *githubapi.RateLimitError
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
	if err := metadata.Execute(ctx, "pause/repo", catalog.ClaimSyncProject); err != nil {
		t.Fatal("recorded upstream error must not escape", err)
	}
	if calls.Load() != 2 {
		t.Fatal("fresh process inherited the old pause", calls.Load())
	}
}
