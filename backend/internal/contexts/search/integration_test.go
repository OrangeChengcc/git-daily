package search

import (
	"context"
	"fmt"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"

	http "gitdaily/api/internal/contexts/search/adapters/inbound/http"

	postgres "gitdaily/api/internal/contexts/search/adapters/outbound/postgres"

	"gitdaily/api/internal/contexts/search/application/indexing"
	"gitdaily/api/internal/contexts/search/application/indexprojects"
	"gitdaily/api/internal/contexts/search/application/refreshindex"
	"gitdaily/api/internal/contexts/search/application/searchprojects"
	"gitdaily/api/internal/testutil"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type fakeEmbedder struct{ fail bool }

func (*fakeEmbedder) Model() string { return "Qwen/Qwen3-Embedding-4B" }
func (f *fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	if f.fail {
		return nil, fmt.Errorf("embedding temporarily unavailable")
	}
	out := make([][]float32, len(texts))
	for i, text := range texts {
		axis := 1
		if strings.Contains(strings.ToLower(text), "browser") || strings.Contains(text, "浏览器") || strings.Contains(strings.ToLower(text), "playwright") {
			axis = 0
		}
		out[i] = integrationTestVector(axis)
	}
	return out, nil
}

func TestHybridSearchPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; isolated schema only")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_search_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ", public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id,github_name,github_description,stars) VALUES('public','microsoft/playwright','playwright','Browser automation and testing',100),('public','linux/linux','linux','Operating system',1000);`); err != nil {
		t.Fatal(err)
	}
	embed := &fakeEmbedder{}
	store := postgres.NewRepository(testutil.GORM(t, pool), projecttasksdb.NewStore)
	search := searchprojects.New(store, embed, nil, projectsdb.NewRepository(testutil.GORM(t, pool), projecttasksdb.NewStore))
	refresh := refreshindex.New(store, embed)
	index := indexprojects.New(store, embed)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Legacy vectors must be rebuilt, never relabeled as the new input pipeline.
	_, err = pool.Exec(ctx, `INSERT INTO project_search_documents(project_id,search_text,embedding,content_hash,embedding_model,pipeline_version)
 VALUES('microsoft/playwright','介绍: 旧站内简介',$1::text::public.vector,repeat('a',64),$2,'qwen3-search-v2')`, postgres.VectorText(integrationTestVector(1)), embed.Model())
	must(err)
	legacyResult, err := search.Search(ctx, "浏览器")
	must(err)
	if !legacyResult.Degraded || legacyResult.IndexedProjects != 0 {
		t.Fatal("legacy embeddings were used before rebuilding", legacyResult)
	}
	must(refresh.Execute(ctx))
	_, err = pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now() WHERE task_type='search' AND status<>'processing' AND next_run_at IS NOT NULL")
	must(err)
	must(refresh.Execute(ctx))
	_, err = pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now() WHERE task_type='search' AND status<>'processing' AND next_run_at IS NOT NULL")
	must(err)
	var count int
	must(pool.QueryRow(ctx, "SELECT count(*) FROM project_tasks WHERE task_type='search'").Scan(&count))
	if count != 2 {
		t.Fatal("duplicate tasks", count)
	}
	jobs, err := store.Claim(ctx, embed.Model(), indexing.Pipeline, 2)
	must(err)
	if len(jobs) != 2 {
		t.Fatal("jobs not claimed")
	}
	must(refresh.Execute(ctx))
	_, err = pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now() WHERE task_type='search' AND status<>'processing' AND next_run_at IS NOT NULL")
	must(err)
	var state string
	must(pool.QueryRow(ctx, "SELECT status FROM project_tasks WHERE task_type='search' AND project_id=$1", jobs[0].ProjectID).Scan(&state))
	if state != "processing" {
		t.Fatal("refresh reset an active lease")
	}
	for _, j := range jobs {
		axis := 1
		if j.ProjectID == "microsoft/playwright" {
			axis = 0
		}
		must(index.Publish(ctx, j, integrationTestVector(axis)))
	}
	result, err := search.Search(ctx, "我想做浏览器自动化")
	must(err)
	if result.Mode != "hybrid" || result.Degraded || len(result.Projects) != 1 || result.Projects[0].ID != "microsoft/playwright" {
		t.Fatalf("semantic search failed: %+v", result)
	}
	if result.Projects[0].Description != "" || result.Projects[0].GitHubDescription == nil || *result.Projects[0].GitHubDescription != "Browser automation and testing" {
		t.Fatal("search must keep localized and GitHub descriptions separate", result.Projects[0])
	}
	result, err = search.Search(ctx, "playwright")
	must(err)
	if len(result.Projects) == 0 || result.Projects[0].ID != "microsoft/playwright" {
		t.Fatal("exact lookup failed", result)
	}
	// Localized descriptions remain searchable/displayable without scheduling or
	// changing embeddings, including when startup reconciliation runs again.
	var beforeSeq int64
	must(pool.QueryRow(ctx, "SELECT requested_seq FROM project_tasks WHERE project_id='microsoft/playwright' AND task_type='search'").Scan(&beforeSeq))
	_, err = pool.Exec(ctx, "UPDATE projects SET description='自动化浏览器工具' WHERE id='microsoft/playwright'")
	must(err)
	must(refresh.Execute(ctx))
	var afterSeq int64
	must(pool.QueryRow(ctx, "SELECT requested_seq FROM project_tasks WHERE project_id='microsoft/playwright' AND task_type='search'").Scan(&afterSeq))
	if beforeSeq != afterSeq {
		t.Fatal("localized description scheduled an embedding update")
	}
	var searchText string
	must(pool.QueryRow(ctx, "SELECT search_text FROM project_search_documents WHERE project_id='microsoft/playwright'").Scan(&searchText))
	if strings.Contains(searchText, "介绍:") || strings.Contains(searchText, "自动化浏览器工具") || !strings.Contains(searchText, "Browser automation and testing") {
		t.Fatal("embedding source includes local description or lost GitHub description", searchText)
	}
	jobs, err = store.Claim(ctx, embed.Model(), indexing.Pipeline, 2)
	must(err)
	if len(jobs) != 0 {
		t.Fatal("localized description requires re-embedding")
	}
	embed.fail = true
	result, err = search.Search(ctx, "自动化浏览器工具")
	must(err)
	if len(result.Projects) != 1 || result.Projects[0].Description != "自动化浏览器工具" {
		t.Fatal("localized description lost keyword matching or display", result)
	}
	result, err = search.Search(ctx, "playwright")
	must(err)
	if !result.Degraded || result.Mode != "keyword" || len(result.Projects) != 1 {
		t.Fatal("keyword fallback failed", result)
	}
	embed.fail = false
	// Changing content while embedding must discard the old result and preserve the last good document.
	mustExec := func(query string, args ...any) { t.Helper(); _, err := pool.Exec(ctx, query, args...); must(err) }
	mustExec("UPDATE projects SET github_description='Browser new features' WHERE id='microsoft/playwright'")
	must(refresh.Execute(ctx))
	_, err = pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now() WHERE task_type='search' AND status<>'processing' AND next_run_at IS NOT NULL")
	must(err)
	jobs, err = store.Claim(ctx, embed.Model(), indexing.Pipeline, 2)
	must(err)
	if len(jobs) != 1 {
		t.Fatal("missing updated job")
	}
	job := jobs[0]
	mustExec("UPDATE projects SET github_description='Browser latest features' WHERE id='microsoft/playwright'")
	must(index.Publish(ctx, job, integrationTestVector(1)))
	var storedHash string
	must(pool.QueryRow(ctx, "SELECT content_hash FROM project_search_documents WHERE project_id=$1", job.ProjectID).Scan(&storedHash))
	if storedHash == job.ContentHash {
		t.Fatal("obsolete embedding replaced good index")
	}
	must(refresh.Execute(ctx))
	_, err = pool.Exec(ctx, "UPDATE project_tasks SET next_run_at=now() WHERE task_type='search' AND status<>'processing' AND next_run_at IS NOT NULL")
	must(err)
	jobs, err = store.Claim(ctx, embed.Model(), indexing.Pipeline, 2)
	must(err)
	if len(jobs) != 1 {
		t.Fatal("missing latest job")
	}
	old := jobs[0]
	mustExec("UPDATE project_tasks SET lease_until=now()-interval '1 second' WHERE task_type='search' AND project_id=$1", old.ProjectID)
	jobs, err = store.Claim(ctx, embed.Model(), indexing.Pipeline, 2)
	must(err)
	if len(jobs) != 1 || jobs[0].Claim.Token != old.Claim.Token+1 {
		t.Fatal("stale lease not recovered")
	}
	must(index.Publish(ctx, old, integrationTestVector(1)))
	must(index.Publish(ctx, jobs[0], integrationTestVector(0)))
	result, err = search.Search(ctx, "浏览器")
	must(err)
	if len(result.Projects) != 1 {
		t.Fatal("recovered job failed", result)
	}
	mustExec("UPDATE projects SET archived=true WHERE id='microsoft/playwright'")
	result, err = search.Search(ctx, "playwright")
	must(err)
	if len(result.Projects) != 0 {
		t.Fatal("archived project leaked", result)
	}
	// Validate public request boundaries.
	for _, query := range []string{"", strings.Repeat("搜", 121)} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/search", nil)
		args := req.URL.Query()
		args.Set("q", query)
		req.URL.RawQuery = args.Encode()
		testutil.HTTP(http.NewHandler(search).Search)(rec, req)
		if rec.Code != 400 {
			t.Fatal("invalid query accepted", rec.Code)
		}
	}
}

func integrationTestVector(axis int) []float32 {
	v := make([]float32, indexing.Dimensions)
	v[axis] = 1
	return v
}
