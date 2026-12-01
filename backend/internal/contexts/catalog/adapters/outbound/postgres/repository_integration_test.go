package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/githubapi"

	"gitdaily/api/internal/adapters/inbound/http/projectview"
	moduleredis "gitdaily/api/internal/contexts/catalog/adapters/outbound/redis"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	"gitdaily/api/internal/contexts/catalog/application/listprojects"
	"gitdaily/api/internal/contexts/catalog/application/syncproject"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	redisplatform "gitdaily/api/internal/platform/redis"
	"gitdaily/api/internal/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestPostgresRedisIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if databaseURL == "" || redisAddr == "" {
		t.Skip("set TEST_DATABASE_URL and TEST_REDIS_ADDR; uses an isolated schema and Redis prefix")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDB(*config.ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	legacySeeds := `INSERT INTO categories(name, position) VALUES ('AI',1),('开发工具',2),('设计',3),('效率',4) ON CONFLICT DO NOTHING;`
	for range 2 {
		if _, err := pool.Exec(ctx, legacySeeds); err != nil {
			t.Fatal(err)
		}
	}
	var projectCount, categoryCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM projects").Scan(&projectCount); err != nil || projectCount != 0 {
		t.Fatal("initialization must leave projects empty", projectCount, err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM categories").Scan(&categoryCount); err != nil || categoryCount != 4 {
		t.Fatal("category seeds must remain idempotent", categoryCount, err)
	}

	// Test-only repositories exercise upgrades and sync independently of production seeds.
	if _, err := pool.Exec(ctx, `INSERT INTO projects (id, name, description, category, fallback_language, position) VALUES
		('shadcn-ui/ui', 'shadcn/ui', '开源 UI 组件库', '设计', 'TypeScript', 1),
		('zz-test/second', 'Second project', 'Integration test fixture', '开发工具', 'Go', 2)`); err != nil {
		t.Fatal(err)
	}

	// Upgrade an existing v1 schema with legacy nested data; selected/curated values survive.
	if _, err := pool.Exec(ctx, "UPDATE projects SET github_description='preserved legacy description', license='MIT', owner_login='legacy', owner_avatar_url='https://example.com/avatar' WHERE id='shadcn-ui/ui'"); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 2); err != nil {
		t.Fatal("repeat migration:", err)
	}
	var legacyDescription string
	if err := pool.QueryRow(ctx, "SELECT github_description FROM projects WHERE id='shadcn-ui/ui'").Scan(&legacyDescription); err != nil || legacyDescription != "preserved legacy description" {
		t.Fatal("upgrade must preserve unrelated metadata", err)
	}
	var removedColumns int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='projects' AND column_name IN ('license','owner_login','owner_avatar_url')", schema).Scan(&removedColumns); err != nil || removedColumns != 0 {
		t.Fatal("nested fields must be removed", err)
	}

	if _, err := provider.UpTo(ctx, 3); err != nil {
		t.Fatal("upgrade to restored metadata:", err)
	}
	if _, err := provider.UpTo(ctx, 3); err != nil {
		t.Fatal("repeat v3 migration:", err)
	}
	var restoredColumns int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='projects' AND column_name IN ('license','owner_login','owner_avatar_url')", schema).Scan(&restoredColumns); err != nil || restoredColumns != 3 {
		t.Fatal("requested columns must be restored", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE projects SET github_name='ui', owner_login='preserved-owner', license='MIT' WHERE id='shadcn-ui/ui'"); err != nil {
		t.Fatal(err)
	}
	var expected, migrated string
	if err := pool.QueryRow(ctx, `SELECT jsonb_agg(
		(to_jsonb(p) - 'name' - 'fallback_language' - 'position') ||
		jsonb_build_object('github_name', COALESCE(NULLIF(github_name, ''), name)) ORDER BY id
	) FROM projects p`).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 14); err != nil {
		t.Fatal("simplify and reorder projects:", err)
	}
	if _, err := provider.UpTo(ctx, 14); err != nil {
		t.Fatal("repeat latest migration:", err)
	}
	if err := pool.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(p) ORDER BY id) FROM projects p").Scan(&migrated); err != nil || migrated != expected {
		t.Fatal("rebuild must preserve every retained value and merge names", err)
	}
	var columns []string
	if err := pool.QueryRow(ctx, "SELECT array_agg(column_name::text ORDER BY ordinal_position) FROM information_schema.columns WHERE table_schema=$1 AND table_name='projects'", schema).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	wantColumns := "id,github_id,github_name,github_full_name,owner_login,owner_avatar_url,description,github_description,category,language,topics,license,stars,forks,subscribers_count,open_issues,default_branch,visibility,archived,disabled,is_fork,is_template,html_url,homepage,clone_url,ssh_url,github_created_at,github_updated_at,pushed_at,synced_at,sync_attempted_at,sync_failed"
	if strings.Join(columns, ",") != wantColumns {
		t.Fatal("unexpected physical column order", columns)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("migrate project content:", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("repeat latest migration:", err)
	}

	redis := redisplatform.NewClient(redisAddr, os.Getenv("TEST_REDIS_PASSWORD"))
	defer redis.Close()
	cache := moduleredis.NewCache(redis, time.Minute)
	prefix := "gitdaily:test:projects:" + schema + ":"
	cache.WithPrefix(prefix)
	defer func() {
		iter := redis.Scan(ctx, 0, prefix+"*", 100).Iterator()
		for iter.Next(ctx) {
			if err := redis.Del(ctx, iter.Val()).Err(); err != nil {
				t.Error(err)
			}
		}
		if err := iter.Err(); err != nil {
			t.Error(err)
		}
	}()
	if err := cache.Invalidate(ctx); err != nil {
		t.Fatal(err)
	}
	store := NewRepository(testutil.GORM(t, pool), projecttasksdb.NewStore)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var path string
		var repoID int
		switch r.URL.Path {
		case "/repos/shadcn-ui/ui":
			repoID = 1
			path = "renamed/upstream-name"
		case "/repositories/1":
			repoID = 1
			path = "transferred/upstream-name"
		case "/repos/zz-test/second", "/repositories/2":
			repoID = 2
			path = "zz-test/second"
		default:
			t.Error("unexpected path (known repositories must be fetched by ID)", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		_, _ = fmt.Fprintf(w, `{"id":%d,"name":"upstream-name","full_name":"%s","html_url":"https://github.com/%s","clone_url":"https://github.com/%s.git","ssh_url":"git@github.com:%s.git","subscribers_count":5,"visibility":"public","disabled":true,"fork":true,"is_template":true,"description":"from upstream","language":null,"stargazers_count":1234,"forks_count":0,"owner":{"login":"restored-owner","avatar_url":"https://avatars.githubusercontent.com/u/42","id":999},"license":{"spdx_id":"MIT","name":"MIT License","key":"mit"},"created_at":"2020-01-01T00:00:00Z","updated_at":"2025-01-01T00:00:00Z","pushed_at":"2025-01-01T00:00:00Z","topics":[]}`, repoID, path, path, path, path)
	}))
	defer upstream.Close()
	service := syncproject.New(store, githubapi.NewClient(upstream.URL, ""), cache)
	query := listprojects.New(store, cache)
	initial, err := query.Execute(ctx)
	if err != nil || len(initial.Projects) != 0 {
		t.Fatalf("unexpected initial response: %+v, %v", initial, err)
	}
	if err := syncDueProjects(ctx, pool, store, service); err != nil {
		t.Fatal(err)
	}
	synced, err := query.Execute(ctx)
	if err != nil || calls != 2 || synced.Unavailable || !synced.Projects[0].DataAvailable || *synced.Projects[0].Stars != 1234 || synced.Projects[0].Forks == nil || *synced.Projects[0].Forks != 0 || synced.Projects[0].Language != "未指定语言" {
		t.Fatalf("unexpected synced response: %+v, %v", synced, err)
	}
	first := synced.Projects[0]
	if first.ID != "shadcn-ui/ui" || first.Description != "开源 UI 组件库" || first.GitHubID == nil || *first.GitHubID != 1 || first.GitHubName == nil || *first.GitHubName != "upstream-name" || first.FullName == nil || *first.FullName != "renamed/upstream-name" || first.HTMLURL == nil || *first.HTMLURL != "https://github.com/renamed/upstream-name" || first.CloneURL == nil || *first.CloneURL != "https://github.com/renamed/upstream-name.git" || first.SSHURL == nil || *first.SSHURL != "git@github.com:renamed/upstream-name.git" || first.SubscribersCount == nil || *first.SubscribersCount != 5 || !first.Disabled || !first.Fork || !first.IsTemplate || first.Visibility == nil || *first.Visibility != "public" {
		t.Fatalf("selected metadata or curated identity mismatch: %+v", first)
	}
	if first.Owner == nil || first.Owner.Login != "restored-owner" || first.Owner.AvatarURL != "https://avatars.githubusercontent.com/u/42" || first.License == nil || *first.License != "MIT" {
		t.Fatalf("requested metadata did not round-trip: %+v", first)
	}
	persisted, err := store.queries.ListProjects(ctx)
	if err != nil || persisted[0].OwnerLogin.String != "restored-owner" || persisted[0].OwnerAvatarUrl.String != "https://avatars.githubusercontent.com/u/42" || persisted[0].License.String != "MIT" {
		t.Fatal("owner/license were not persisted", err)
	}
	encoded, err := json.Marshal(projectview.NewProjectResponse(first))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, ignored := range []string{"tags", "category", "categories", "name", "position", "fallbackLanguage", "organization", "custom_properties", "size", "temp_clone_token"} {
		if _, exists := fields[ignored]; exists {
			t.Fatalf("API leaked excluded field %s", ignored)
		}
	}

	// A subsequent transfer must recover failed status without changing the
	// application ID, curated content or existing favorites.
	if _, err := pool.Exec(ctx, `WITH u AS (
		INSERT INTO users(github_id, github_login, registration_number)
		VALUES (999999,'migration-test',1) RETURNING id
	) INSERT INTO user_favorites(user_id,project_id) SELECT id,'shadcn-ui/ui' FROM u`); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkSyncFailed(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now()-interval '1 second' WHERE task_type='metadata'"); err != nil {
		t.Fatal(err)
	}
	if err := syncDueProjects(ctx, pool, store, service); err != nil {
		t.Fatal("recover repository transfer:", err)
	}
	synced, err = query.Execute(ctx)
	if err != nil || synced.Unavailable || calls != 4 {
		t.Fatal("transfer must clear failed status and invalidate cached warning", synced, calls, err)
	}
	moved, err := store.GetProject(ctx, "transferred/upstream-name")
	if err != nil || moved.ID != first.ID || moved.GitHubID == nil || *moved.GitHubID != 1 || moved.Description != first.Description {
		t.Fatal("transfer must retain identity and application content", moved, err)
	}
	stable, err := store.GetProject(ctx, first.ID)
	if err != nil || stable.FullName == nil || *stable.FullName != "transferred/upstream-name" {
		t.Fatal("old application URLs must still resolve to current metadata", stable, err)
	}
	var favorites int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM user_favorites WHERE project_id=$1", first.ID).Scan(&favorites); err != nil || favorites != 1 {
		t.Fatal("repository transfer must preserve favorite associations", favorites, err)
	}

	lastSuccess := *synced.Projects[0].SyncedAt
	rows, err := store.queries.ListProjects(ctx)
	if err != nil || len(rows) != 2 || rows[0].Stars.Int64 != 1234 {
		t.Fatal("legacy seeds must preserve synchronized data", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now()-interval '1 second' WHERE task_type='metadata'"); err != nil {
		t.Fatal(err)
	}
	failureService := syncproject.New(store, &metadataFixture{err: errors.New("upstream offline")}, cache)
	if err := syncDueProjects(ctx, pool, store, failureService); err != nil {
		t.Fatal("recorded upstream failures must not escape", err)
	}
	stale, err := query.Execute(ctx)
	if err != nil || !stale.Unavailable || !stale.Projects[0].DataAvailable || *stale.Projects[0].Stars != 1234 || !stale.Projects[0].SyncedAt.Equal(lastSuccess) {
		t.Fatal("failed sync must preserve persisted data", err)
	}

	_, oldRevision, err := cache.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := redis.Set(ctx, prefix+oldRevision, "null", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	recovered, err := query.Execute(ctx)
	if err != nil || len(recovered.Projects) != 2 || *recovered.Projects[0].Stars != 1234 {
		t.Fatal("invalid cache payload must fall back to PostgreSQL", err)
	}
	if err := cache.Invalidate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set(ctx, initial, oldRevision); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cache.Get(ctx); err == nil {
		t.Fatal("stale in-flight cache writes must not revive invalidated data")
	}

	release, acquired, err := store.TrySyncLock(ctx)
	if err != nil || !acquired {
		t.Fatal("acquire sync lock", err)
	}
	defer release()
	if _, err := pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now()-interval '1 second' WHERE task_type='metadata'"); err != nil {
		t.Fatal(err)
	}
	another := &metadataFixture{}
	if err := syncDueProjects(ctx, pool, store, syncproject.New(store, another, cache)); err != nil || another.calls != 0 {
		t.Fatal("concurrent worker must skip locked sync", err)
	}
	// A successful upstream null must clear old optional metadata, not leave stale values.
	payload, err := githubapi.NewClient(upstream.URL, "").GetRepository(ctx, "shadcn-ui/ui")
	if err != nil {
		t.Fatal(err)
	}
	payload.Owner, payload.License = nil, nil
	if err := store.Save(ctx, first.ID, payload); err != nil {
		t.Fatal(err)
	}
	cleared, err := store.queries.ListProjects(ctx)
	if err != nil || cleared[0].OwnerLogin.Valid || cleared[0].OwnerAvatarUrl.Valid || cleared[0].License.Valid {
		t.Fatal("null metadata must clear persisted values", err)
	}
	if p := projectFromRow(cleared[0]); p.Owner != nil || p.License != nil {
		t.Fatal("empty metadata must remain optional in API")
	}
	payload.Owner = &githubapi.Owner{Login: "restored-owner", AvatarURL: "https://avatars.githubusercontent.com/u/42"}
	payload.License = &githubapi.License{SPDXID: "NOASSERTION", Name: "Custom License"}
	if err := store.Save(ctx, first.ID, payload); err != nil {
		t.Fatal(err)
	}
	restored, err := store.queries.ListProjects(ctx)
	if err != nil || restored[0].License.String != "Custom License" {
		t.Fatal("license name fallback must persist", err)
	}
	// New rows no longer require a curated name, fallback language or position.
	if _, err := pool.Exec(ctx, `INSERT INTO projects (id, github_name, stars,visibility) VALUES
		('test/high', 'high', 9999,'public'),
		('aa-test/unsynced', NULL, NULL,'public')`); err != nil {
		t.Fatal(err)
	}
	ordered, err := store.queries.ListProjects(ctx)
	if err != nil || len(ordered) != 4 || ordered[0].ID != "test/high" || ordered[1].ID != "shadcn-ui/ui" || ordered[2].ID != "zz-test/second" || ordered[3].ID != "aa-test/unsynced" {
		t.Fatal("sort must use descending stars, stable id ties and nulls last", err)
	}

	if err := pool.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(p) ORDER BY id) FROM projects p").Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 3); err != nil {
		t.Fatal("restore old required columns:", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("reapply simplification:", err)
	}
	if err := pool.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(p) ORDER BY id) FROM projects p").Scan(&migrated); err != nil {
		t.Fatal(err)
	}
	// Rollback derives a required old name for the unsynced row; Up carries it forward.
	var expectedRows, migratedRows []map[string]any
	if err := json.Unmarshal([]byte(expected), &expectedRows); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(migrated), &migratedRows); err != nil {
		t.Fatal(err)
	}
	if len(migratedRows) != len(expectedRows) {
		t.Fatal("rollback/upgrade lost projects")
	}
	for i := range expectedRows {
		if expectedRows[i]["github_name"] == nil {
			expectedRows[i]["github_name"] = strings.Split(expectedRows[i]["id"].(string), "/")[1]
			// Generated text follows the derived name restored by the old schema.
			expectedRows[i]["search_match_text"] = strings.ToLower(expectedRows[i]["id"].(string) + " " + expectedRows[i]["github_name"].(string) + "  ")
		}
	}
	expectedJSON, _ := json.Marshal(expectedRows)
	migratedJSON, _ := json.Marshal(migratedRows)
	if string(expectedJSON) != string(migratedJSON) {
		for i, row := range expectedRows {
			for key, want := range row {
				if fmt.Sprint(want) != fmt.Sprint(migratedRows[i][key]) {
					t.Logf("%s: %s changed from %v to %v", row["id"], key, want, migratedRows[i][key])
				}
			}
		}
		t.Fatal("rollback/upgrade must preserve all retained values")
	}

	imported := payload
	imported.ID, imported.Name, imported.FullName = 10001, "imported", "test/imported"
	importer := importproject.New(store)
	result, err := importer.Execute(ctx, imported)
	if err != nil || !result.Inserted {
		t.Fatal("new import must atomically insert full metadata", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE projects SET description='AI 中文总结' WHERE id='test/imported'`); err != nil {
		t.Fatal(err)
	}
	imported.FullName, imported.Name = "renamed/imported", "renamed"
	result, err = importer.Execute(ctx, imported)
	if err != nil || result.Inserted {
		t.Fatal("GitHub numeric ID must deduplicate renamed repositories", err)
	}
	var savedID, savedDescription, savedPath string
	var savedStars int64
	if err := pool.QueryRow(ctx, "SELECT id, description, github_full_name, stars FROM projects WHERE github_id=10001").Scan(&savedID, &savedDescription, &savedPath, &savedStars); err != nil || savedID != "test/imported" || savedDescription != "AI 中文总结" || savedPath != "renamed/imported" || savedStars != 1234 {
		t.Fatal("reimport must preserve stable ID, Chinese summary while refreshing metadata", err)
	}
	imported.ID, imported.FullName = 10002, "test/imported"
	if _, err := importer.Execute(ctx, imported); err == nil {
		t.Fatal("path reuse by a different GitHub ID must not overwrite the old project")
	}
	var duplicateCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM projects WHERE github_id=10001 OR github_id=10002").Scan(&duplicateCount); err != nil || duplicateCount != 1 {
		t.Fatal("import must not duplicate or partially write repos", err)
	}

	t.Log("migrations, reordered columns, name merge, star sorting, idempotent legacy seeds, metadata, cache, locking and resumable-import persistence verified")
}

type metadataFixture struct {
	err   error
	calls int
}

func syncDueProjects(ctx context.Context, pool *pgxpool.Pool, store *Repository, service *syncproject.UseCase) error {
	rows, err := pool.Query(ctx, `SELECT project_id FROM project_tasks
WHERE task_type='metadata' AND status<>'processing' AND next_run_at<=now()
ORDER BY project_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var failures []error
	for _, id := range ids {
		if err := service.Execute(ctx, id, store.ClaimSyncProject); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (f *metadataFixture) GetRepository(context.Context, string) (githubapi.Repository, error) {
	f.calls++
	return githubapi.Repository{}, f.err
}
func (f *metadataFixture) GetRepositoryByID(context.Context, int64) (githubapi.Repository, error) {
	f.calls++
	return githubapi.Repository{}, f.err
}

// GitHub may omit visibility on some payloads; an unknown value must not fail
// the update or overwrite the stored visibility, which would revoke access.
func TestSavePreservesStoredVisibilityWhenGitHubOmitsIt(t *testing.T) {
	ctx, db := testutil.Database(t)
	if err := db.Exec(`INSERT INTO projects(id, visibility) VALUES ('owner/repo', 'public')`).Error; err != nil {
		t.Fatal(err)
	}
	subscribers := int64(0)
	repo := githubapi.Repository{ID: 42, Name: "repo", FullName: "owner/repo", Topics: []string{}, SubscribersCount: &subscribers}
	if err := NewRepository(db, projecttasksdb.NewStore).Save(ctx, "owner/repo", repo); err != nil {
		t.Fatalf("unknown visibility must not fail the metadata update: %v", err)
	}
	var visibility string
	if err := db.Raw("SELECT visibility FROM projects WHERE id = ?", "owner/repo").Scan(&visibility).Error; err != nil {
		t.Fatal(err)
	}
	if visibility != "public" {
		t.Fatalf("stored visibility must be preserved, got %q", visibility)
	}
}
