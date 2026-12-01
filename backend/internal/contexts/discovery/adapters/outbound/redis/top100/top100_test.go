package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	projectsapp "gitdaily/api/internal/contexts/catalog/application"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	modulehttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/top100"

	listtop100 "gitdaily/api/internal/contexts/discovery/application/queries/listtop100"
	synctop100 "gitdaily/api/internal/contexts/discovery/application/usecases/synctop100"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTop100Store struct {
	board                  listtop100.Board
	boardErr               error
	rows                   []projectsapp.ProjectRecord
	rowErr                 error
	imports                int
	published              []string
	locked, metadataLocked bool
	unlocks                int
	metadataAttempts       int
	publishCalls           int
	publishErr             error
	existing               map[int64]string
	requestedIDs           []string
}

func (f *fakeTop100Store) Load(context.Context) (listtop100.Board, error) {
	return f.board, f.boardErr
}
func (f *fakeTop100Store) ExistingTop100Projects(context.Context, []int64) (map[int64]string, error) {
	return f.existing, nil
}
func (f *fakeTop100Store) ProjectRecordsByIDs(_ context.Context, ids []string) ([]projectsapp.ProjectRecord, error) {
	f.requestedIDs = append([]string{}, ids...)
	return f.rows, f.rowErr
}
func (f *fakeTop100Store) Save(_ context.Context, board listtop100.Board) error {
	if f.publishErr != nil {
		return f.publishErr
	}
	if err := ValidateBoard(board); err != nil {
		return err
	}
	f.publishCalls++
	f.published = append([]string{}, board.ProjectIDs...)
	f.board = board
	f.boardErr = nil
	return nil
}
func (f *fakeTop100Store) Import(_ context.Context, repo githubapi.Repository) (bool, error) {
	f.imports++
	if f.existing == nil {
		f.existing = map[int64]string{}
	}
	f.existing[repo.ID] = repo.FullName
	return true, nil
}

func (f *fakeTop100Store) Execute(ctx context.Context, repo githubapi.Repository) (catalogapi.ImportResult, error) {
	changed, err := f.Import(ctx, repo)
	return catalogapi.ImportResult{ID: repo.FullName, Changed: changed}, err
}

func (f *fakeTop100Store) TryTop100SyncLock(context.Context) (func(), bool, error) {
	return func() { f.unlocks++ }, !f.locked, nil
}

func (f *fakeTop100Store) TrySyncLock(context.Context) (func(), bool, error) {
	f.metadataAttempts++
	return func() { f.unlocks++ }, !f.metadataLocked, nil
}

type fakeTop100Client struct {
	result                   githubapi.SearchResult
	searchCalls, detailCalls int
	query                    string
	searchErr                error
	failAt                   int
	wrongIdentity            bool
}

func (f *fakeTop100Client) SearchRepositories(_ context.Context, query string, page int) (githubapi.SearchResult, error) {
	f.searchCalls++
	f.query = query
	if page != 1 {
		return githubapi.SearchResult{}, fmt.Errorf("only one global search page is needed")
	}
	return f.result, f.searchErr
}

func (f *fakeTop100Client) GetRepository(_ context.Context, path string) (githubapi.Repository, error) {
	f.detailCalls++
	if f.failAt == f.detailCalls {
		return githubapi.Repository{}, fmt.Errorf("upstream unavailable")
	}
	for _, repo := range f.result.Items {
		if repo.FullName == path {
			if f.wrongIdentity {
				repo.ID++
			}
			return repo, nil
		}
	}
	return githubapi.Repository{}, fmt.Errorf("unknown repository")
}

type fakeTop100Cache struct {
	synctop100.ProjectCache
	invalidations int
}

type blockingTop100Store struct {
	fakeTop100Store
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func (s *blockingTop100Store) ProjectRecordsByIDs(ctx context.Context, ids []string) ([]projectsapp.ProjectRecord, error) {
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
	rows := make([]projectsapp.ProjectRecord, len(ids))
	for i, id := range ids {
		rows[i] = projectsapp.ProjectRecord{Project: projectsapp.Project{ID: id, DataAvailable: true}}
	}
	return rows, nil
}

func (f *fakeTop100Cache) Invalidate(context.Context) error { f.invalidations++; return nil }

func top100Fixture() githubapi.SearchResult {
	result := githubapi.SearchResult{TotalCount: 1000000}
	for index := range listtop100.BoardSize {
		stars, zero := int64(1000000-index), int64(0)
		result.Items = append(result.Items, githubapi.Repository{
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
	store := &fakeTop100Store{boardErr: listtop100.ErrNotFound}
	client := &fakeTop100Client{result: top100Fixture()}
	cache := &fakeTop100Cache{}
	service := synctop100.New(store, store, client, store, cache)
	service.ConfigureTiming(func() time.Time { return at }, 0)
	if err := service.Sync(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if client.query != "stars:>0 is:public fork:true" || client.searchCalls != 1 || client.detailCalls != 100 || store.imports != 100 || store.publishCalls != 1 || cache.invalidations != 1 || store.unlocks != 2 {
		t.Fatal("must fetch global ranking once, refresh metadata and publish atomically", client, store, cache)
	}
	for i, id := range store.published {
		if id != fmt.Sprintf("source/repo%d", i+1) {
			t.Fatal("must preserve source order", store.published)
		}
	}
	// A fresh service (process restart) still consults the stored acquisition time.
	restarted := synctop100.New(store, store, client, store, cache)
	restarted.ConfigureTiming(func() time.Time { return at.Add(listtop100.RefreshInterval - time.Second) }, 0)
	if err := restarted.Sync(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if client.searchCalls != 1 || store.metadataAttempts != 1 {
		t.Fatal("current weekly board must skip all upstream and metadata work")
	}
	restarted.ConfigureTiming(func() time.Time { return at.Add(listtop100.RefreshInterval) }, 0)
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
	store := &fakeTop100Store{boardErr: listtop100.ErrNotFound, metadataLocked: true, existing: map[int64]string{}}
	for id := int64(1); id <= 100; id++ {
		store.existing[id] = fmt.Sprintf("source/repo%d", id)
	}
	client := &fakeTop100Client{result: top100Fixture()}
	cache := &fakeTop100Cache{}
	service := synctop100.New(store, store, client, store, cache)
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
			store := &fakeTop100Store{board: boardFixture(at.Add(-8 * 24 * time.Hour))}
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
				client.searchErr = &githubapi.RateLimitError{RetryAt: at.Add(time.Hour)}
			}
			cache := &fakeTop100Cache{}
			service := synctop100.New(store, store, client, store, cache)
			service.ConfigureTiming(nil, 0)
			if err := service.Sync(context.Background(), false); err == nil {
				t.Fatal("must reject failed or incomplete collection")
			}
			if store.publishCalls != 0 || !store.board.FetchedAt.Equal(at.Add(-8*24*time.Hour)) {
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
		store := &fakeTop100Store{boardErr: listtop100.ErrNotFound, locked: !metadata, metadataLocked: metadata}
		client := &fakeTop100Client{}
		service := synctop100.New(store, store, client, store, nil)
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
	store := &fakeTop100Store{board: boardFixture(at)}
	for index := range 20 {
		store.rows = append(store.rows, projectsapp.ProjectRecord{Project: listtop100.Project{ID: store.board.ProjectIDs[80+index], DataAvailable: true}})
	}
	client := &fakeTop100Client{}
	service := synctop100.New(store, store, client, store, nil)
	request := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		testutil.HTTP(modulehttp.NewTop100Handler(service.Query()).List)(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}
	recorder := request("/api/v1/top100?page=5")
	var response modulehttp.Top100Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || len(response.Projects) != 20 || response.Projects[0].Rank != 81 || response.Page != 5 || response.Total != 100 || client.searchCalls != 0 {
		t.Fatal("must read only stored page", response)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if _, exists := payload["snapshotId"]; exists {
		t.Fatal("current board response must not expose snapshot IDs")
	}
	for _, page := range []string{"", "0", "6", "-1", "1.5", "abc", "999999999999999999999", "1&page=2"} {
		if request("/api/v1/top100?page="+page).Code != 400 {
			t.Fatal("invalid page must fail", page)
		}
	}
	store.boardErr = listtop100.ErrNotFound
	recorder = request("/api/v1/top100")
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || response.Projects == nil || len(response.Projects) != 0 || !response.Unavailable || response.UpdatedAt != nil {
		t.Fatal("unsynced board must be empty without pool fallback", response)
	}
	store.boardErr = nil
	service.ConfigureTiming(func() time.Time { return at.Add(listtop100.RefreshInterval) }, 0)
	result, err := service.Query().List(context.Background(), 1)
	if err != nil || !result.Unavailable || len(result.Projects) != 0 {
		t.Fatal("overdue board must remain readable", result, err)
	}
	store.boardErr = errors.New("database unavailable")
	if request("/api/v1/top100").Code != 503 {
		t.Fatal("Redis failure must return 503")
	}
}

func TestTop100CoalescesConcurrentHydration(t *testing.T) {
	at := time.Now()
	store := &blockingTop100Store{fakeTop100Store: fakeTop100Store{board: boardFixture(at)}, started: make(chan struct{}, 1), release: make(chan struct{})}
	service := synctop100.New(store, store, &fakeTop100Client{}, store, nil)
	results := make(chan error, 2)
	go func() { _, err := service.Query().List(context.Background(), 1); results <- err }()
	<-store.started
	go func() { _, err := service.Query().List(context.Background(), 1); results <- err }()
	time.Sleep(20 * time.Millisecond)
	close(store.release)
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if store.calls.Load() != 1 {
		t.Fatalf("expected one shared hydration, got %d", store.calls.Load())
	}
}

func boardFixture(at time.Time) listtop100.Board {
	board := listtop100.Board{FetchedAt: at}
	for i := 1; i <= 100; i++ {
		board.ProjectIDs = append(board.ProjectIDs, fmt.Sprintf("source/repo%d", i))
	}
	return board
}

func TestTop100RedisWriteFailurePreservesBoard(t *testing.T) {
	previous := boardFixture(time.Now().Add(-8 * 24 * time.Hour))
	store := &fakeTop100Store{board: previous, publishErr: errors.New("Redis unavailable"), existing: map[int64]string{}}
	for i, id := range previous.ProjectIDs {
		store.existing[int64(i+1)] = id
	}
	client := &fakeTop100Client{result: top100Fixture()}
	service := synctop100.New(store, store, client, store, nil)
	if err := service.Sync(context.Background(), false); err == nil {
		t.Fatal("write failure must surface")
	}
	if !store.board.FetchedAt.Equal(previous.FetchedAt) || store.publishCalls != 0 {
		t.Fatal("failed Redis write must not advance successful time")
	}
}

func TestTop100PageOmitsMissingOrNonpublicMembers(t *testing.T) {
	board := boardFixture(time.Now())
	store := &fakeTop100Store{board: board, rows: []projectsapp.ProjectRecord{
		{Project: listtop100.Project{ID: board.ProjectIDs[21], DataAvailable: true}},
		{Project: listtop100.Project{ID: board.ProjectIDs[20], DataAvailable: true}, SyncFailed: true},
	}}
	service := synctop100.New(store, store, &fakeTop100Client{}, store, nil)
	result, err := service.Query().List(context.Background(), 2)
	if err != nil || len(result.Projects) != 2 || result.Total != 100 || !result.Unavailable {
		t.Fatal(result, err)
	}
	if len(store.requestedIDs) != 20 || store.requestedIDs[0] != board.ProjectIDs[20] {
		t.Fatal("must read only the requested page's project IDs", store.requestedIDs)
	}
	for i, p := range result.Projects {
		if p.Rank != 21+i || p.ID != board.ProjectIDs[20+i] {
			t.Fatal("must preserve Redis order and ranks", p)
		}
	}
	if result.Projects[0].ID == "" || result.Projects[1].ID == "" {
		t.Fatal("only currently public metadata may appear")
	}
	store.rowErr = errors.New("database unavailable")
	if _, err := service.Query().List(context.Background(), 2); err == nil {
		t.Fatal("project read failure must surface")
	}
}

func TestTop100RebuildsInvalidStoredBoard(t *testing.T) {
	store := &fakeTop100Store{boardErr: listtop100.ErrInvalidBoard}
	client := &fakeTop100Client{result: top100Fixture()}
	service := synctop100.New(store, store, client, store, nil)
	service.ConfigureTiming(nil, 0)
	if err := service.Sync(context.Background(), false); err != nil || store.publishCalls != 1 {
		t.Fatal("corrupt board must be rebuilt", err)
	}
}
