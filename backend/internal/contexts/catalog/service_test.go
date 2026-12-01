package projects

import (
	"context"
	"errors"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"

	modulehttp "gitdaily/api/internal/contexts/catalog/adapters/inbound/http"

	application "gitdaily/api/internal/contexts/catalog/application"
	"gitdaily/api/internal/contexts/catalog/application/queries/listprojects"
	"gitdaily/api/internal/contexts/catalog/application/usecases/syncproject"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type fakeStore struct {
	rows       []application.ProjectRecord
	candidates []syncproject.Candidate
	err        error
	locked     bool
	saves      int
	failures   int
}

type blockingListStore struct {
	fakeStore
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func (s *blockingListStore) ListProjects(ctx context.Context) ([]application.ProjectRecord, error) {
	s.calls.Add(1)
	select {
	case s.started <- struct{}{}:
	default:
	}
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return []application.ProjectRecord{{Project: application.Project{ID: "shared/repo"}}}, nil
}

func (s *fakeStore) PublicProjectIDs(_ context.Context, ids []string) ([]string, error) {
	return ids, s.err
}

func (s *fakeStore) ListProjects(context.Context) ([]application.ProjectRecord, error) {
	return s.rows, s.err
}

func (s *fakeStore) Save(context.Context, string, githubapi.Repository) error { s.saves++; return nil }
func (s *fakeStore) MarkSyncFailed(context.Context, string) error             { s.failures++; return nil }
func (s *fakeStore) TrySyncLock(context.Context) (func(), bool, error) {
	return func() {}, !s.locked, nil
}

func ptr[T any](v T) *T { return &v }

func (s *fakeStore) SaveClaimed(context.Context, syncproject.Candidate, githubapi.Repository, time.Time, time.Time) (bool, error) {
	s.saves++
	return true, nil
}

func (s *fakeStore) FailClaimed(context.Context, syncproject.Candidate, time.Time, time.Time, string) (bool, error) {
	s.failures++
	return true, nil
}

type fakeGitHub struct {
	err   error
	calls int
	paths []string
	ids   []int64
}

func (g *fakeGitHub) GetRepository(_ context.Context, path string) (githubapi.Repository, error) {
	g.calls++
	g.paths = append(g.paths, path)
	return githubapi.Repository{}, g.err
}

func (g *fakeGitHub) GetRepositoryByID(_ context.Context, id int64) (githubapi.Repository, error) {
	g.calls++
	g.ids = append(g.ids, id)
	return githubapi.Repository{ID: id, FullName: "renamed/repo"}, g.err
}

func TestSyncUsesStableGitHubIDAfterTransfer(t *testing.T) {
	for _, fetchErr := range []error{nil, errors.New("repository deleted")} {
		store := &fakeStore{rows: []application.ProjectRecord{{Project: application.Project{ID: "old/repo", GitHubID: ptr(int64(42))}}}}
		upstream := &fakeGitHub{err: fetchErr}
		cache := &fakeCache{}
		err := syncproject.New(store, upstream, cache).Execute(context.Background(), "old/repo", store.claim)
		if len(upstream.ids) != 1 || upstream.ids[0] != 42 || len(upstream.paths) != 0 {
			t.Fatal("must use the stable ID without falling back to a potentially reused path", upstream)
		}
		if fetchErr == nil {
			if err != nil || store.saves != 1 || store.failures != 0 || cache.invalidations != 1 {
				t.Fatal("transferred metadata must be saved and cached status invalidated", err)
			}
		} else if err != nil || store.saves != 0 || store.failures != 1 || cache.invalidations != 1 {
			t.Fatal("unavailable ID must preserve existing metadata", err)
		}
	}
}

type fakeCache struct {
	result        listprojects.Result
	err           error
	invalidations int
	writes        int
}

func (c *fakeCache) Get(context.Context) (listprojects.Result, string, error) {
	return c.result, "0", c.err
}
func (c *fakeCache) Set(context.Context, listprojects.Result, string) error {
	c.writes++
	return nil
}
func (c *fakeCache) Invalidate(context.Context) error { c.invalidations++; return nil }

func TestFailedSyncPreservesSuccessfulMetadata(t *testing.T) {
	row := application.ProjectRecord{Project: application.Project{ID: "owner/repo", Stars: ptr(int64(123)), SyncedAt: ptr(time.Now()), DataAvailable: true}}
	store := &fakeStore{rows: []application.ProjectRecord{row}}
	upstream := &fakeGitHub{err: errors.New("rate limited")}
	cache := &fakeCache{}
	err := syncproject.New(store, upstream, cache).Execute(context.Background(), "owner/repo", store.claim)
	if err != nil || store.saves != 0 || store.failures != 1 || *store.rows[0].Project.Stars != 123 || cache.invalidations != 1 {
		t.Fatal("sync failure must mark status, keep metadata and invalidate cache")
	}
}

func TestSyncLockPreventsDuplicateRequests(t *testing.T) {
	store := &fakeStore{locked: true, rows: []application.ProjectRecord{{Project: application.Project{ID: "owner/repo"}}}}
	upstream := &fakeGitHub{}
	if err := syncproject.New(store, upstream, nil).Execute(context.Background(), "owner/repo", store.claim); err != nil {
		t.Fatal(err)
	}
	if upstream.calls != 0 {
		t.Fatal("locked sync must not call upstream")
	}
}

func TestRateLimitStopsRoundWithoutMarkingRepositoriesFailed(t *testing.T) {
	store := &fakeStore{rows: []application.ProjectRecord{{Project: application.Project{ID: "first/repo"}}}}
	upstream := &fakeGitHub{err: &githubapi.RateLimitError{RetryAt: time.Now().Add(time.Hour)}}
	if err := syncproject.New(store, upstream, nil).Execute(context.Background(), "first/repo", store.claim); err == nil || upstream.calls != 1 || store.failures != 0 {
		t.Fatal("rate limit must stop without marking the project failed")
	}
}

func TestSyncUsesCurrentRepositoryPathForStableID(t *testing.T) {
	store := &fakeStore{candidates: []syncproject.Candidate{
		{ID: "stable/repo", Repository: "renamed/repo"},
	}}
	upstream := &fakeGitHub{}
	cache := &fakeCache{}
	if err := syncproject.New(store, upstream, cache).Execute(context.Background(), "stable/repo", store.claim); err != nil {
		t.Fatal(err)
	}
	if len(upstream.paths) != 1 || upstream.paths[0] != "renamed/repo" {
		t.Fatal(upstream.paths)
	}
	if cache.invalidations != 1 {
		t.Fatal("invalidate after a changed project", cache.invalidations)
	}
}

func (s *fakeStore) claim(_ context.Context, id string, _ time.Time) ([]syncproject.Candidate, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.candidates != nil {
		for _, candidate := range s.candidates {
			if candidate.ID == id {
				return []syncproject.Candidate{candidate}, nil
			}
		}
		return nil, nil
	}
	for _, row := range s.rows {
		if row.Project.ID != id {
			continue
		}
		path := row.Project.ID
		if row.Project.FullName != nil {
			path = *row.Project.FullName
		}
		var ghID int64
		if row.Project.GitHubID != nil {
			ghID = *row.Project.GitHubID
		}
		return []syncproject.Candidate{{ID: row.Project.ID, Repository: path, GitHubID: ghID}}, nil
	}
	return nil, nil
}

func TestCacheOutageFallsBackToDatabase(t *testing.T) {
	store := &fakeStore{rows: []application.ProjectRecord{{Project: application.Project{ID: "owner/repo", Language: "Go", Stars: ptr(int64(0)), SyncedAt: ptr(time.Now()), DataAvailable: true}, SyncFailed: true}}}
	cache := &fakeCache{err: errors.New("redis offline")}
	result, err := listprojects.New(store, cache).Execute(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Projects) != 1 || !result.Projects[0].DataAvailable || !result.Unavailable || *result.Projects[0].Stars != 0 {
		t.Fatal("last known metadata must survive Redis and GitHub failures")
	}
}

func TestCacheHitFailsClosedWhenVisibilityUnavailable(t *testing.T) {
	store := &fakeStore{err: errors.New("database unavailable")}
	cache := &fakeCache{result: listprojects.Result{Projects: []application.Project{{ID: "cached/repo"}}}}
	result, err := listprojects.New(store, cache).Execute(context.Background())
	if err == nil || len(result.Projects) != 0 {
		t.Fatal("visibility outage must not expose cached metadata")
	}
}

func TestListCoalescesConcurrentCacheMisses(t *testing.T) {
	store := &blockingListStore{started: make(chan struct{}, 1), release: make(chan struct{})}
	service := listprojects.New(store, nil)
	results := make(chan error, 2)
	go func() { _, err := service.Execute(context.Background()); results <- err }()
	<-store.started
	go func() { _, err := service.Execute(context.Background()); results <- err }()
	time.Sleep(20 * time.Millisecond)
	close(store.release)
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if store.calls.Load() != 1 {
		t.Fatalf("expected one shared database read, got %d", store.calls.Load())
	}
}

func TestMissingMetadataAndEmptyLists(t *testing.T) {
	service := listprojects.New(&fakeStore{rows: []application.ProjectRecord{{Project: application.Project{ID: "owner/repo", Language: "未指定语言"}}}}, nil)
	result, err := service.Execute(context.Background())
	if err != nil || result.Projects[0].Stars != nil || result.Projects[0].DataAvailable || !result.Unavailable || result.Projects[0].Language != "未指定语言" {
		t.Fatal("unsynced repository must report unavailable metadata")
	}
	empty, err := listprojects.New(&fakeStore{}, nil).Execute(context.Background())
	if err != nil || empty.Projects == nil {
		t.Fatal("JSON lists must be arrays, not null")
	}
}

func TestHandlerDatabaseFailure(t *testing.T) {
	service := listprojects.New(&fakeStore{err: errors.New("internal connection details")}, nil)
	response := httptest.NewRecorder()
	testutil.HTTP(modulehttp.NewHandler(service).List)(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil))
	if response.Code != http.StatusServiceUnavailable || response.Body.String() != "{\"error\":\"项目数据暂时不可用\"}\n" {
		t.Fatal("must return safe 503 JSON")
	}
}

func (s *fakeStore) Release(context.Context, []projecttasksapp.Claim) error { return nil }

type revokedStore struct{ fakeStore }

func (*revokedStore) PublicProjectIDs(context.Context, []string) ([]string, error) {
	return []string{"public/repo"}, nil
}
func TestCachedCatalogRevalidatesRevokedProjects(t *testing.T) {
	cache := &fakeCache{result: listprojects.Result{Projects: []application.Project{{ID: "public/repo"}, {ID: "private/repo"}, {ID: "unknown/repo"}}}}
	result, err := listprojects.New(&revokedStore{}, cache).Execute(context.Background())
	if err != nil || len(result.Projects) != 1 || result.Projects[0].ID != "public/repo" {
		t.Fatal("cached nonpublic metadata escaped", result, err)
	}
	if len(cache.result.Projects) != 3 {
		t.Fatal("validation mutated shared cache snapshot")
	}
}
