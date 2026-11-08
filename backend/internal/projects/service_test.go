package projects

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projecttasks"
	"gitdaily/api/internal/testutil"

	"github.com/jackc/pgx/v5/pgtype"
)

type fakeStore struct {
	rows       []projectCatalogRow
	candidates []listProjectSyncCandidatesRow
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

func (s *blockingListStore) ListProjects(ctx context.Context) ([]ProjectRecord, error) {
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
	return []ProjectRecord{{Project: Project{ID: "shared/repo"}}}, nil
}

func (s *fakeStore) PublicProjectIDs(_ context.Context, ids []string) ([]string, error) {
	return ids, s.err
}

func (s *fakeStore) ListProjects(context.Context) ([]ProjectRecord, error) {
	items := make([]ProjectRecord, 0, len(s.rows))
	for _, v := range s.rows {
		items = append(items, ProjectRecord{Project: projectFromRow(v), SyncFailed: v.SyncFailed})
	}
	return items, s.err
}

func (s *fakeStore) Save(context.Context, string, github.Repository) error { s.saves++; return nil }
func (s *fakeStore) MarkSyncFailed(context.Context, string) error          { s.failures++; return nil }
func (s *fakeStore) TrySyncLock(context.Context) (func(), bool, error) {
	return func() {}, !s.locked, nil
}

func (s *fakeStore) rawCandidates(_ context.Context, _ time.Time, limit int32) ([]listProjectSyncCandidatesRow, error) {
	if s.candidates != nil {
		return s.candidates[:min(len(s.candidates), int(limit))], s.err
	}
	var rows []listProjectSyncCandidatesRow
	for _, row := range s.rows {
		path := row.ID
		if row.GithubFullName.Valid {
			path = row.GithubFullName.String
		}
		rows = append(rows, listProjectSyncCandidatesRow{ID: row.ID, GithubID: row.GithubID, Repository: path})
	}
	return rows[:min(len(rows), int(limit))], s.err
}

func (s *fakeStore) ListSyncCandidates(ctx context.Context, due time.Time, size int32) ([]SyncCandidate, error) {
	rows, err := s.rawCandidates(ctx, due, size)
	items := make([]SyncCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, SyncCandidate{ID: v.ID, GitHubID: v.GithubID.Int64, Repository: v.Repository, FailureCount: v.FailureCount})
	}
	return items, err
}

func (s *fakeStore) SaveClaimed(context.Context, SyncCandidate, github.Repository, time.Time, time.Time) (bool, error) {
	s.saves++
	return true, nil
}

func (s *fakeStore) FailClaimed(context.Context, SyncCandidate, time.Time, time.Time, string) (bool, error) {
	s.failures++
	return true, nil
}

type fakeGitHub struct {
	err   error
	calls int
	paths []string
	ids   []int64
}

func (g *fakeGitHub) GetRepository(_ context.Context, path string) (github.Repository, error) {
	g.calls++
	g.paths = append(g.paths, path)
	return github.Repository{}, g.err
}

func (g *fakeGitHub) GetRepositoryByID(_ context.Context, id int64) (github.Repository, error) {
	g.calls++
	g.ids = append(g.ids, id)
	return github.Repository{ID: id, FullName: "renamed/repo"}, g.err
}

func TestSyncUsesStableGitHubIDAfterTransfer(t *testing.T) {
	for _, fetchErr := range []error{nil, errors.New("repository deleted")} {
		store := &fakeStore{rows: []projectCatalogRow{{ID: "old/repo", GithubID: number(42)}}}
		upstream := &fakeGitHub{err: fetchErr}
		cache := &fakeCache{}
		err := NewService(store, upstream, cache).Sync(context.Background())
		if len(upstream.ids) != 1 || upstream.ids[0] != 42 || len(upstream.paths) != 0 {
			t.Fatal("must use the stable ID without falling back to a potentially reused path", upstream)
		}
		if fetchErr == nil {
			if err != nil || store.saves != 1 || store.failures != 0 || cache.invalidations != 1 {
				t.Fatal("transferred metadata must be saved and cached status invalidated", err)
			}
		} else if err == nil || store.saves != 0 || store.failures != 1 {
			t.Fatal("unavailable ID must preserve existing metadata", err)
		}
	}
}

type fakeCache struct {
	result        ListResult
	err           error
	invalidations int
	writes        int
}

func (c *fakeCache) Get(context.Context) (ListResult, string, error) { return c.result, "0", c.err }
func (c *fakeCache) Set(context.Context, ListResult, string) error   { c.writes++; return nil }
func (c *fakeCache) Invalidate(context.Context) error                { c.invalidations++; return nil }

func TestFailedSyncPreservesSuccessfulMetadata(t *testing.T) {
	row := projectCatalogRow{ID: "owner/repo", Stars: number(123), SyncedAt: timestamp(time.Now())}
	store := &fakeStore{rows: []projectCatalogRow{row}}
	upstream := &fakeGitHub{err: errors.New("rate limited")}
	cache := &fakeCache{}
	err := NewService(store, upstream, cache).Sync(context.Background())
	if err == nil || store.saves != 0 || store.failures != 1 || store.rows[0].Stars.Int64 != 123 || cache.invalidations != 1 {
		t.Fatal("sync failure must mark status, keep metadata and invalidate cache")
	}
}

func TestSyncLockPreventsDuplicateRequests(t *testing.T) {
	store := &fakeStore{locked: true, rows: []projectCatalogRow{{ID: "owner/repo"}}}
	upstream := &fakeGitHub{}
	if err := NewService(store, upstream, nil).Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if upstream.calls != 0 {
		t.Fatal("locked sync must not call upstream")
	}
}

func TestRateLimitStopsRoundWithoutMarkingRepositoriesFailed(t *testing.T) {
	store := &fakeStore{rows: []projectCatalogRow{{ID: "first/repo"}, {ID: "second/repo"}}}
	upstream := &fakeGitHub{err: &github.RateLimitError{RetryAt: time.Now().Add(time.Hour)}}
	if err := NewService(store, upstream, nil).Sync(context.Background()); err == nil || upstream.calls != 1 || store.failures != 0 {
		t.Fatal("rate limit must stop the round without marking untouched data failed")
	}
}

func TestSyncUsesDatabaseCandidateOrderAndCurrentRepositoryPath(t *testing.T) {
	store := &fakeStore{candidates: []listProjectSyncCandidatesRow{
		{ID: "stable/repo", Repository: "renamed/repo"},
		{ID: "old/repo", Repository: "old/repo"},
		{ID: "recent/repo", Repository: "recent/repo"},
	}}
	upstream := &fakeGitHub{}
	cache := &fakeCache{}
	if err := NewService(store, upstream, cache).Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(upstream.paths) != 3 || upstream.paths[0] != "renamed/repo" || upstream.paths[1] != "old/repo" || upstream.paths[2] != "recent/repo" {
		t.Fatal(upstream.paths)
	}
	if cache.invalidations != 1 {
		t.Fatal("invalidate once per batch", cache.invalidations)
	}
}

func TestCacheOutageFallsBackToDatabase(t *testing.T) {
	store := &fakeStore{rows: []projectCatalogRow{{ID: "owner/repo", Language: pgtype.Text{String: "Go", Valid: true}, Stars: number(0), SyncedAt: timestamp(time.Now()), SyncFailed: true}}}
	cache := &fakeCache{err: errors.New("redis offline")}
	result, err := NewService(store, nil, cache).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Projects) != 1 || !result.Projects[0].DataAvailable || !result.Unavailable || *result.Projects[0].Stars != 0 {
		t.Fatal("last known metadata must survive Redis and GitHub failures")
	}
}

func TestCacheHitFailsClosedWhenVisibilityUnavailable(t *testing.T) {
	store := &fakeStore{err: errors.New("database unavailable")}
	cache := &fakeCache{result: ListResult{Projects: []Project{{ID: "cached/repo"}}}}
	result, err := NewService(store, nil, cache).List(context.Background())
	if err == nil || len(result.Projects) != 0 {
		t.Fatal("visibility outage must not expose cached metadata")
	}
}

func TestListCoalescesConcurrentCacheMisses(t *testing.T) {
	store := &blockingListStore{started: make(chan struct{}, 1), release: make(chan struct{})}
	service := NewService(store, nil, nil)
	results := make(chan error, 2)
	go func() { _, err := service.List(context.Background()); results <- err }()
	<-store.started
	go func() { _, err := service.List(context.Background()); results <- err }()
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
	service := NewService(&fakeStore{rows: []projectCatalogRow{{ID: "owner/repo"}}}, nil, nil)
	result, err := service.List(context.Background())
	if err != nil || result.Projects[0].Stars != nil || result.Projects[0].DataAvailable || !result.Unavailable || result.Projects[0].Language != "未指定语言" {
		t.Fatal("unsynced repository must report unavailable metadata")
	}
	empty, err := NewService(&fakeStore{}, nil, nil).List(context.Background())
	if err != nil || empty.Projects == nil {
		t.Fatal("JSON lists must be arrays, not null")
	}
}

func TestHandlerDatabaseFailure(t *testing.T) {
	service := NewService(&fakeStore{err: errors.New("internal connection details")}, nil, nil)
	response := httptest.NewRecorder()
	testutil.HTTP(NewHandler(service).List)(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil))
	if response.Code != http.StatusServiceUnavailable || response.Body.String() != "{\"error\":\"项目数据暂时不可用\"}\n" {
		t.Fatal("must return safe 503 JSON")
	}
}

func TestLanguageWithoutGitHubLanguage(t *testing.T) {
	p := projectFromRow(projectCatalogRow{SyncedAt: timestamp(time.Now()), Language: pgtype.Text{}})
	if p.Language != "未指定语言" {
		t.Fatal("null upstream language should not retain guessed language")
	}
}

func TestLicenseLabel(t *testing.T) {
	for _, test := range []struct {
		name    string
		license *github.License
		want    string
	}{
		{"missing", nil, ""},
		{"empty", &github.License{}, ""},
		{"SPDX", &github.License{SPDXID: "MIT", Name: "MIT License"}, "MIT"},
		{"unrecognized", &github.License{SPDXID: "NOASSERTION", Name: "Custom License"}, "Custom License"},
		{"missing SPDX", &github.License{Name: "Custom License"}, "Custom License"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := licenseLabel(test.license)
			if test.want == "" {
				if got != nil {
					t.Fatal("missing license must remain null")
				}
				return
			}
			if got == nil || *got != test.want {
				t.Fatalf("want %s, got %v", test.want, got)
			}
		})
	}
}

func (s *fakeStore) Release(context.Context, []projecttasks.Claim) error { return nil }

type revokedStore struct{ fakeStore }

func (*revokedStore) PublicProjectIDs(context.Context, []string) ([]string, error) {
	return []string{"public/repo"}, nil
}
func TestCachedCatalogRevalidatesRevokedProjects(t *testing.T) {
	cache := &fakeCache{result: ListResult{Projects: []Project{{ID: "public/repo"}, {ID: "private/repo"}, {ID: "unknown/repo"}}}}
	result, err := NewService(&revokedStore{}, nil, cache).List(context.Background())
	if err != nil || len(result.Projects) != 1 || result.Projects[0].ID != "public/repo" {
		t.Fatal("cached nonpublic metadata escaped", result, err)
	}
	if len(cache.result.Projects) != 3 {
		t.Fatal("validation mutated shared cache snapshot")
	}
}
