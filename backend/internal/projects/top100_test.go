package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5"
)

type fakeTop100Store struct {
	snapshot               db.Top100Snapshot
	latestErr              error
	rows                   []Top100Project
	rowFailed              bool
	rowErr                 error
	imports                int
	published              []int64
	locked, metadataLocked bool
	unlocks                int
	metadataAttempts       int
	page, publishCalls     int
	paused                 time.Time
	existing               map[int64]bool
}

func (f *fakeTop100Store) LatestTop100Snapshot(context.Context) (Top100Snapshot, error) {
	err := f.latestErr
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return Top100Snapshot{ID: f.snapshot.ID, ProjectCount: int(f.snapshot.ProjectCount), FetchedAt: f.snapshot.FetchedAt.Time}, err
}

func (f *fakeTop100Store) ExistingTop100GitHubIDs(context.Context, []int64) (map[int64]bool, error) {
	return f.existing, nil
}

func (f *fakeTop100Store) ListTop100Entries(_ context.Context, _ int64, page int) ([]Top100Project, bool, error) {
	f.page = page
	return f.rows, f.rowFailed, f.rowErr
}

func (f *fakeTop100Store) PublishTop100(_ context.Context, ids []int64, at time.Time) error {
	f.publishCalls++
	f.published = append([]int64{}, ids...)
	f.snapshot = db.Top100Snapshot{ID: f.snapshot.ID + 1, ProjectCount: int16(len(ids)), FetchedAt: timestamp(at), PublishedAt: timestamp(at)}
	f.latestErr = nil
	return nil
}

func (f *fakeTop100Store) ImportRepository(context.Context, github.Repository) (bool, error) {
	f.imports++
	return true, nil
}

func (f *fakeTop100Store) TryTop100SyncLock(context.Context) (func(), bool, error) {
	return func() { f.unlocks++ }, !f.locked, nil
}

func (f *fakeTop100Store) TrySyncLock(context.Context) (func(), bool, error) {
	f.metadataAttempts++
	return func() { f.unlocks++ }, !f.metadataLocked, nil
}

func (f *fakeTop100Store) SyncPausedUntil(context.Context) (time.Time, error) { return f.paused, nil }
func (f *fakeTop100Store) PauseSync(_ context.Context, until time.Time) error {
	f.paused = until
	return nil
}

type fakeTop100Client struct {
	result                   github.SearchResult
	searchCalls, detailCalls int
	query                    string
	searchErr                error
	failAt                   int
	wrongIdentity            bool
}

func (f *fakeTop100Client) SearchRepositories(_ context.Context, query string, page int) (github.SearchResult, error) {
	f.searchCalls++
	f.query = query
	if page != 1 {
		return github.SearchResult{}, fmt.Errorf("only one global search page is needed")
	}
	return f.result, f.searchErr
}

func (f *fakeTop100Client) GetRepository(_ context.Context, path string) (github.Repository, error) {
	f.detailCalls++
	if f.failAt == f.detailCalls {
		return github.Repository{}, fmt.Errorf("upstream unavailable")
	}
	for _, repo := range f.result.Items {
		if repo.FullName == path {
			if f.wrongIdentity {
				repo.ID++
			}
			return repo, nil
		}
	}
	return github.Repository{}, fmt.Errorf("unknown repository")
}

type fakeTop100Cache struct {
	ProjectCache
	invalidations int
}

func (f *fakeTop100Cache) Invalidate(context.Context) error { f.invalidations++; return nil }

func top100Fixture() github.SearchResult {
	result := github.SearchResult{TotalCount: 1000000}
	for index := range top100Limit {
		stars, zero := int64(1000000-index), int64(0)
		result.Items = append(result.Items, github.Repository{
			ID: int64(index + 1), Name: fmt.Sprintf("repo%d", index+1), FullName: fmt.Sprintf("source/repo%d", index+1),
			Stars: &stars, Forks: &zero, SubscribersCount: &zero, Visibility: "public",
			Topics: []string{},
			Fork:   index == 0, Archived: index == 1,
		})
	}
	return result
}

func TestTop100WeeklySync(t *testing.T) {
	at := time.Now()
	store := &fakeTop100Store{latestErr: pgx.ErrNoRows}
	client := &fakeTop100Client{result: top100Fixture()}
	cache := &fakeTop100Cache{}
	service := NewTop100Service(store, client, cache)
	service.now = func() time.Time { return at }
	service.requestInterval = 0
	if err := service.Sync(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if client.query != "stars:>0 is:public fork:true" || client.searchCalls != 1 || client.detailCalls != 100 || store.imports != 100 || store.publishCalls != 1 || cache.invalidations != 1 || store.unlocks != 2 {
		t.Fatal("must fetch global ranking once, refresh metadata and publish atomically", client, store, cache)
	}
	for i, id := range store.published {
		if id != int64(i+1) {
			t.Fatal("must preserve source order", store.published)
		}
	}
	// A fresh service (process restart) still consults the stored acquisition time.
	restarted := NewTop100Service(store, client, cache)
	restarted.now = func() time.Time { return at.Add(top100Interval - time.Second) }
	restarted.requestInterval = 0
	if err := restarted.Sync(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if client.searchCalls != 1 || store.metadataAttempts != 1 {
		t.Fatal("current weekly board must skip all upstream and metadata work")
	}
	restarted.now = func() time.Time { return at.Add(top100Interval) }
	if err := restarted.Sync(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if store.publishCalls != 2 {
		t.Fatal("week-old board must refresh")
	}
	if err := restarted.Sync(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if store.publishCalls != 3 {
		t.Fatal("manual refresh must bypass weekly age check")
	}
}

func TestTop100ExistingProjectsReuseCurrentMetadata(t *testing.T) {
	store := &fakeTop100Store{latestErr: pgx.ErrNoRows, metadataLocked: true, existing: map[int64]bool{}}
	for id := int64(1); id <= 100; id++ {
		store.existing[id] = true
	}
	client := &fakeTop100Client{result: top100Fixture()}
	cache := &fakeTop100Cache{}
	service := NewTop100Service(store, client, cache)
	if err := service.Sync(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if client.searchCalls != 1 || client.detailCalls != 0 || store.metadataAttempts != 0 || store.imports != 0 || store.publishCalls != 1 || cache.invalidations != 0 {
		t.Fatal("existing top projects must publish without full metadata refresh or metadata lock")
	}
}

func TestTop100RejectsBadRankingAndPreservesPrevious(t *testing.T) {
	for _, name := range []string{"incomplete", "short", "duplicate", "duplicate path", "unsorted", "missing stars", "changed identity", "detail failure", "search failure"} {
		t.Run(name, func(t *testing.T) {
			at := time.Now()
			store := &fakeTop100Store{snapshot: db.Top100Snapshot{ID: 42, ProjectCount: 100, FetchedAt: timestamp(at.Add(-8 * 24 * time.Hour))}}
			client := &fakeTop100Client{result: top100Fixture()}
			switch name {
			case "incomplete":
				client.result.Incomplete = true
			case "short":
				client.result.Items = client.result.Items[:99]
			case "duplicate":
				client.result.Items[1].ID = client.result.Items[0].ID
			case "duplicate path":
				client.result.Items[1].FullName = client.result.Items[0].FullName
			case "unsorted":
				client.result.Items[0], client.result.Items[1] = client.result.Items[1], client.result.Items[0]
			case "missing stars":
				client.result.Items[1].Stars = nil
			case "changed identity":
				client.wrongIdentity = true
			case "detail failure":
				client.failAt = 4
			case "search failure":
				client.searchErr = &github.RateLimitError{RetryAt: at.Add(time.Hour)}
			}
			cache := &fakeTop100Cache{}
			service := NewTop100Service(store, client, cache)
			service.requestInterval = 0
			if err := service.Sync(context.Background(), false); err == nil {
				t.Fatal("must reject failed or incomplete collection")
			}
			if store.publishCalls != 0 || store.snapshot.ID != 42 {
				t.Fatal("previous board must survive")
			}
			if store.imports > 0 && cache.invalidations != 1 {
				t.Fatal("partial metadata updates must invalidate cache")
			}
		})
	}
}

func TestTop100Locks(t *testing.T) {
	for _, metadata := range []bool{false, true} {
		store := &fakeTop100Store{latestErr: pgx.ErrNoRows, locked: !metadata, metadataLocked: metadata}
		client := &fakeTop100Client{}
		service := NewTop100Service(store, client, nil)
		client.result = top100Fixture()
		if err := service.Sync(context.Background(), false); err == nil || client.detailCalls != 0 {
			t.Fatal("busy locks must prevent imports and publication")
		}
		if metadata && store.unlocks != 1 {
			t.Fatal("ranking lock must be released when metadata is busy")
		}
	}
}

func TestTop100HTTPReadDoesNotFetchGitHub(t *testing.T) {
	at := time.Now()
	store := &fakeTop100Store{snapshot: db.Top100Snapshot{ID: 1, ProjectCount: 100, FetchedAt: timestamp(at)}}
	for index := range 20 {
		store.rows = append(store.rows, Top100Project{Project: Project{ID: fmt.Sprintf("repo/%d", index)}, Rank: 81 + index})
	}
	client := &fakeTop100Client{}
	service := NewTop100Service(store, client, nil)
	request := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		NewTop100Handler(service).List(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}
	recorder := request("/api/v1/top100?page=5")
	var response Top100Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || len(response.Projects) != 20 || response.Projects[0].Rank != 81 || response.Page != 5 || response.Total != 100 || client.searchCalls != 0 {
		t.Fatal("must read only stored page", response)
	}
	for _, page := range []string{"", "0", "6", "-1", "1.5", "abc", "999999999999999999999", "1&page=2"} {
		if request("/api/v1/top100?page="+page).Code != 400 {
			t.Fatal("invalid page must fail", page)
		}
	}
	store.latestErr = pgx.ErrNoRows
	recorder = request("/api/v1/top100")
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || response.Projects == nil || len(response.Projects) != 0 || !response.Unavailable || response.SnapshotID != nil {
		t.Fatal("unsynced board must be empty without pool fallback", response)
	}
	store.latestErr = nil
	service.now = func() time.Time { return at.Add(top100Interval) }
	response, err := service.List(context.Background(), 1)
	if err != nil || !response.Unavailable || len(response.Projects) != 20 {
		t.Fatal("overdue board must remain readable", response, err)
	}
	store.latestErr = errors.New("database unavailable")
	if request("/api/v1/top100").Code != 503 {
		t.Fatal("database failure must return 503")
	}
}
