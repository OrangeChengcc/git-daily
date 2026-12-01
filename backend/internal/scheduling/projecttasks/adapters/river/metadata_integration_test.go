package riverjobs_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riverqueue/river/rivertype"

	ghclient "gitdaily/api/internal/adapters/outbound/githubapi"
	projectdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	"gitdaily/api/internal/contexts/catalog/application/syncproject"
	taskdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	riverjobs "gitdaily/api/internal/scheduling/projecttasks/adapters/river"
	taskcontracts "gitdaily/api/internal/scheduling/projecttasks/contracts"
	"gitdaily/api/internal/shared/github"
	"gitdaily/api/internal/testutil"
)

func TestRiverMetadataLifecycle(t *testing.T) {
	_, db := testutil.Database(t)
	ctx := t.Context()
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := riverjobs.Migrate(ctx, sqlDB); err != nil {
			t.Fatal(err)
		}
	}
	const projectID = "owner/original"
	store := projectdb.NewRepository(db, taskdb.NewStore)
	tasks := taskdb.NewRepository(db)
	firstRequest := make(chan struct{})
	proceed := make(chan struct{})
	var calls atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusOK)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repositories/42" {
			t.Errorf("GitHub path = %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if calls.Add(1) == 1 {
			close(firstRequest)
			select {
			case <-proceed:
			case <-r.Context().Done():
				return
			}
		}
		response := int(status.Load())
		if response == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "7200")
		}
		w.WriteHeader(response)
		if response == http.StatusOK {
			_, _ = io.WriteString(w, `{
				"id":42,"name":"renamed","full_name":"owner/renamed","visibility":"public",
				"stargazers_count":100,"forks_count":3,"subscribers_count":5,"topics":[],
				"html_url":"https://github.com/owner/renamed","clone_url":"https://github.com/owner/renamed.git",
				"ssh_url":"git@github.com:owner/renamed.git","default_branch":"main",
				"created_at":"2020-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"
			}`)
		}
	}))
	defer upstream.Close()
	service := syncproject.New(store, ghclient.NewClient(upstream.URL, ""), nil)
	ready := make(chan struct{})
	runtime, err := riverjobs.NewProjectTaskRuntime(sqlDB, riverjobs.ProjectTaskRuntimeOptions{
		Ready: ready,
		MetadataSync: func(ctx context.Context, id string) error {
			return service.Execute(ctx, id, store.ClaimSyncProject)
		},
		MetadataInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	enqueue := func(want int) {
		t.Helper()
		if count, err := runtime.EnqueueDue(ctx, 50); err != nil || count != want {
			t.Fatalf("EnqueueDue = %d, %v; want %d", count, err, want)
		}
	}
	stars, forks, subscribers := int64(50), int64(3), int64(5)
	if _, err := importproject.New(store).Execute(ctx, github.Repository{
		ID: 42, Name: "original", FullName: projectID, Visibility: "public",
		Stars: &stars, Forks: &forks, SubscribersCount: &subscribers, Topics: []string{},
	}); err != nil {
		t.Fatal(err)
	}
	enqueue(0)
	if err := tasks.Request(ctx, projectID, taskcontracts.Metadata); err != nil {
		t.Fatal(err)
	}
	enqueue(1)
	enqueue(0)
	if err := runtime.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := runtime.Stop(stop); err != nil {
			t.Error(err)
		}
	}()
	stateIs := func(state rivertype.JobState) bool {
		var got string
		if err := sqlDB.QueryRowContext(ctx, "SELECT state::text FROM river_job WHERE kind='project_metadata' ORDER BY id DESC LIMIT 1").Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got == string(state)
	}
	waitFor(t, func() bool { return stateIs(rivertype.JobStateRunning) })
	if calls.Load() != 0 {
		t.Fatal("metadata started before initial Trending completed")
	}
	close(ready)
	select {
	case <-firstRequest:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not call GitHub")
	}
	if err := tasks.Request(ctx, projectID, taskcontracts.Metadata); err != nil {
		t.Fatal(err)
	}
	close(proceed)
	waitFor(t, func() bool { return stateIs(rivertype.JobStateCompleted) })
	project, err := store.GetProject(ctx, "owner/renamed")
	if err != nil || project.ID != projectID || project.Stars == nil || *project.Stars != 100 {
		t.Fatalf("updated project = %+v, %v", project, err)
	}

	status.Store(http.StatusServiceUnavailable)
	enqueue(1)
	waitFor(t, func() bool { return stateIs(rivertype.JobStateCompleted) })
	var failures int
	var next time.Time
	if err := sqlDB.QueryRowContext(ctx, "SELECT failure_count,next_run_at FROM project_tasks WHERE project_id=$1 AND task_type='metadata'", projectID).Scan(&failures, &next); err != nil {
		t.Fatal(err)
	}
	if failures != 1 || calls.Load() != 2 || time.Until(next) < 59*time.Minute || time.Until(next) > time.Hour {
		t.Fatalf("upstream failure = %d failures, %d calls, next %s", failures, calls.Load(), next)
	}
	enqueue(0)

	status.Store(http.StatusTooManyRequests)
	if err := tasks.Request(ctx, projectID, taskcontracts.Metadata); err != nil {
		t.Fatal(err)
	}
	enqueue(1)
	waitFor(t, func() bool { return stateIs(rivertype.JobStateScheduled) })
	if err := sqlDB.QueryRowContext(ctx, "SELECT failure_count FROM project_tasks WHERE project_id=$1 AND task_type='metadata'", projectID).Scan(&failures); err != nil {
		t.Fatal(err)
	}
	if failures != 1 || calls.Load() != 3 {
		t.Fatalf("rate limit = %d failures, %d calls", failures, calls.Load())
	}
	enqueue(0)
}

func waitFor(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for !done() {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for River job state")
		case <-tick.C:
		}
	}
}
