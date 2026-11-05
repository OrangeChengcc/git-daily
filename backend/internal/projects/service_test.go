package projects

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5/pgtype"
)

type fakeStore struct {
	rows       []db.ProjectCatalog
	candidates []db.ListProjectSyncCandidatesRow
	paused     time.Time
	err        error
	locked     bool
	saves      int
	failures   int
}

func (s *fakeStore) ListProjects(context.Context) ([]ProjectRecord, error) {
	items := make([]ProjectRecord, 0, len(s.rows))
	for _, v := range s.rows {
		items = append(items, ProjectRecord{Project: projectFromRow(v), SyncFailed: v.SyncFailed})
	}
	return items, s.err
}

func (s *fakeStore) ListTags(context.Context) ([]string, error)            { return []string{"AI"}, s.err }
func (s *fakeStore) Save(context.Context, string, github.Repository) error { s.saves++; return nil }
func (s *fakeStore) MarkSyncFailed(context.Context, string) error          { s.failures++; return nil }
func (s *fakeStore) TrySyncLock(context.Context) (func(), bool, error) {
	return func() {}, !s.locked, nil
}

func (s *fakeStore) rawCandidates(_ context.Context, _ time.Time, limit int32) ([]db.ListProjectSyncCandidatesRow, error) {
	if s.candidates != nil {
		return s.candidates[:min(len(s.candidates), int(limit))], s.err
	}
	var rows []db.ListProjectSyncCandidatesRow
	for _, row := range s.rows {
		path := row.ID
		if row.GithubFullName.Valid {
			path = row.GithubFullName.String
		}
		rows = append(rows, db.ListProjectSyncCandidatesRow{ID: row.ID, GithubID: row.GithubID, Repository: path})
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

func (s *fakeStore) SaveChecked(context.Context, string, github.Repository, time.Time, time.Time) (bool, error) {
	s.saves++
	return true, nil
}

func (s *fakeStore) RecordSyncFailure(context.Context, string, time.Time, time.Time) (bool, error) {
	s.failures++
	return true, nil
}

func (s *fakeStore) SyncPausedUntil(context.Context) (time.Time, error) { return s.paused, nil }
func (s *fakeStore) PauseSync(_ context.Context, until time.Time) error { s.paused = until; return nil }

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
		store := &fakeStore{rows: []db.ProjectCatalog{{ID: "old/repo", GithubID: number(42)}}}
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
	result        ListResponse
	err           error
	invalidations int
	writes        int
}

func (c *fakeCache) Get(context.Context) (ListResponse, string, error) { return c.result, "0", c.err }
func (c *fakeCache) Set(context.Context, ListResponse, string) error   { c.writes++; return nil }
func (c *fakeCache) Invalidate(context.Context) error                  { c.invalidations++; return nil }

func TestFailedSyncPreservesSuccessfulMetadata(t *testing.T) {
	row := db.ProjectCatalog{ID: "owner/repo", Stars: number(123), SyncedAt: timestamp(time.Now())}
	store := &fakeStore{rows: []db.ProjectCatalog{row}}
	upstream := &fakeGitHub{err: errors.New("rate limited")}
	cache := &fakeCache{}
	err := NewService(store, upstream, cache).Sync(context.Background())
	if err == nil || store.saves != 0 || store.failures != 1 || store.rows[0].Stars.Int64 != 123 || cache.invalidations != 1 {
		t.Fatal("sync failure must mark status, keep metadata and invalidate cache")
	}
}

func TestSyncLockPreventsDuplicateRequests(t *testing.T) {
	store := &fakeStore{locked: true, rows: []db.ProjectCatalog{{ID: "owner/repo"}}}
	upstream := &fakeGitHub{}
	if err := NewService(store, upstream, nil).Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if upstream.calls != 0 {
		t.Fatal("locked sync must not call upstream")
	}
}

func TestRateLimitStopsRoundWithoutMarkingRepositoriesFailed(t *testing.T) {
	store := &fakeStore{rows: []db.ProjectCatalog{{ID: "first/repo"}, {ID: "second/repo"}}}
	upstream := &fakeGitHub{err: &github.RateLimitError{RetryAt: time.Now().Add(time.Hour)}}
	if err := NewService(store, upstream, nil).Sync(context.Background()); err == nil || upstream.calls != 1 || store.failures != 0 {
		t.Fatal("rate limit must stop the round without marking untouched data failed")
	}
}

func TestSyncUsesDatabaseCandidateOrderAndCurrentRepositoryPath(t *testing.T) {
	store := &fakeStore{candidates: []db.ListProjectSyncCandidatesRow{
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
	store := &fakeStore{rows: []db.ProjectCatalog{{ID: "owner/repo", Language: pgtype.Text{String: "Go", Valid: true}, Stars: number(0), SyncedAt: timestamp(time.Now()), SyncFailed: true}}}
	cache := &fakeCache{err: errors.New("redis offline")}
	result, err := NewService(store, nil, cache).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Projects) != 1 || !result.Projects[0].DataAvailable || !result.Unavailable || *result.Projects[0].Stars != 0 {
		t.Fatal("last known metadata must survive Redis and GitHub failures")
	}
}

func TestCacheHitDoesNotReadDatabase(t *testing.T) {
	store := &fakeStore{err: errors.New("database unavailable")}
	cache := &fakeCache{result: ListResponse{Projects: []Project{{ID: "cached/repo"}}, Categories: []string{}}}
	result, err := NewService(store, nil, cache).List(context.Background())
	if err != nil || result.Projects[0].ID != "cached/repo" {
		t.Fatal("expected cached response")
	}
}

func TestMissingMetadataAndEmptyLists(t *testing.T) {
	service := NewService(&fakeStore{rows: []db.ProjectCatalog{{ID: "owner/repo"}}}, nil, nil)
	result, err := service.List(context.Background())
	if err != nil || result.Projects[0].Stars != nil || result.Projects[0].DataAvailable || !result.Unavailable || result.Projects[0].Language != "未指定语言" {
		t.Fatal("unsynced repository must report unavailable metadata")
	}
	empty, err := NewService(&fakeStore{}, nil, nil).List(context.Background())
	if err != nil || empty.Projects == nil || empty.Categories == nil {
		t.Fatal("JSON lists must be arrays, not null")
	}
}

func TestHandlerDatabaseFailure(t *testing.T) {
	service := NewService(&fakeStore{err: errors.New("internal connection details")}, nil, nil)
	response := httptest.NewRecorder()
	NewHandler(service).List(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil))
	if response.Code != http.StatusServiceUnavailable || response.Body.String() != "{\"error\":\"项目数据暂时不可用\"}\n" {
		t.Fatal("must return safe 503 JSON")
	}
}

func TestLanguageWithoutGitHubLanguage(t *testing.T) {
	p := projectFromRow(db.ProjectCatalog{SyncedAt: timestamp(time.Now()), Language: pgtype.Text{}})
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
