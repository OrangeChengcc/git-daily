package search

import (
	"context"

	postgres "gitdaily/api/internal/contexts/search/adapters/outbound/postgres"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"

	"gitdaily/api/internal/contexts/search/application/indexprojects"
	"gitdaily/api/internal/contexts/search/application/refreshindex"
	"gitdaily/api/internal/testutil"
	"testing"
)

type countingEmbedder struct {
	fakeEmbedder
	batches []int
}

func (e *countingEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	e.batches = append(e.batches, len(texts))
	return e.fakeEmbedder.Embed(ctx, texts)
}

func TestScanIndexesOnlyNewChangedOrOutdatedDocuments(t *testing.T) {
	ctx, db := testutil.Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string) { t.Helper(); must(db.Exec(query).Error) }
	scalar := func(query string) string {
		t.Helper()
		var value string
		must(db.Raw(query).Row().Scan(&value))
		return value
	}
	embed := &countingEmbedder{}
	store := postgres.NewRepository(db, projecttasksdb.NewStore)
	refresh := refreshindex.New(store, embed)
	index := indexprojects.New(store, embed)
	exec(`INSERT INTO projects(visibility,id,github_name,github_description,archived) VALUES('public','owner/browser','browser','Browser automation',false),('public','owner/os','os','Operating system',false),('public','owner/archived','archived','Archived browser',true)`)
	if scalar(`SELECT count(*)::text FROM project_tasks WHERE task_type='search' AND next_run_at IS NOT NULL`) != "0" {
		t.Fatal("new projects queued before a scan")
	}
	must(refresh.Execute(ctx))
	n, err := index.Execute(ctx)
	must(err)
	if n != 2 || len(embed.batches) != 1 || embed.batches[0] != 2 {
		t.Fatal("scan did not batch only eligible new projects", n, embed.batches)
	}
	unchangedDocument := scalar(`SELECT to_jsonb(d)::text FROM project_search_documents d WHERE project_id='owner/os'`)
	must(refresh.Execute(ctx))
	n, err = index.Execute(ctx)
	must(err)
	if n != 0 || len(embed.batches) != 1 {
		t.Fatal("unchanged scan called embedding", n, embed.batches)
	}
	exec(`UPDATE projects SET github_description='Browser testing',topics=ARRAY['automation'] WHERE id='owner/browser';
 UPDATE projects SET github_description='Browser testing latest' WHERE id='owner/browser';
 INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES('owner/browser','https://example.com/README.md',repeat('a',64),'Browser README',14,now());
 INSERT INTO projects(visibility,id,github_name,github_description) VALUES('public','owner/new','new','New repository')`)
	n, err = index.Execute(ctx)
	must(err)
	if n != 0 || len(embed.batches) != 1 {
		t.Fatal("content change called embedding before reconciliation")
	}
	must(refresh.Execute(ctx))
	// A repeated scan must not duplicate pending requests.
	must(refresh.Execute(ctx))
	n, err = index.Execute(ctx)
	must(err)
	if n != 2 || len(embed.batches) != 2 || embed.batches[1] != 2 {
		t.Fatal("scan did not coalesce changes with the new project", n, embed.batches)
	}
	if unchangedDocument != scalar(`SELECT to_jsonb(d)::text FROM project_search_documents d WHERE project_id='owner/os'`) {
		t.Fatal("scan rewrote an unchanged document")
	}
	text := scalar(`SELECT search_text FROM project_search_documents WHERE project_id='owner/browser'`)
	if text == "" || scalar(`SELECT count(*)::text FROM project_search_documents WHERE project_id='owner/browser' AND search_text LIKE '%Browser testing latest%' AND search_text LIKE '%Browser README%' AND search_text LIKE '%automation%'`) != "1" {
		t.Fatal("scan did not use the latest content", text)
	}
	// Same text still requires a rebuild if model/pipeline changed. A missing
	// task is repaired by the scan rather than silently losing the project.
	exec(`UPDATE project_search_documents SET pipeline_version='old-pipeline' WHERE project_id='owner/browser';
 UPDATE project_search_documents SET embedding_model='old-model' WHERE project_id='owner/os';
 DELETE FROM project_tasks WHERE project_id='owner/browser' AND task_type='search'`)
	must(refresh.Execute(ctx))
	n, err = index.Execute(ctx)
	must(err)
	if n != 2 || len(embed.batches) != 3 || embed.batches[2] != 2 {
		t.Fatal("scan missed changed versions or a missing task", n, embed.batches)
	}
	// Keep the last good vector and retry delay if the provider fails. Another
	// scan must not reset the failure state or immediately repeat the API call.
	lastGood := scalar(`SELECT to_jsonb(d)::text FROM project_search_documents d WHERE project_id='owner/browser'`)
	exec(`UPDATE projects SET github_description='Browser next generation' WHERE id='owner/browser'`)
	must(refresh.Execute(ctx))
	embed.fail = true
	_, err = index.Execute(ctx)
	if err == nil || len(embed.batches) != 4 {
		t.Fatal("expected provider failure", err, embed.batches)
	}
	failedTask := scalar(`SELECT to_jsonb(t)::text FROM project_tasks t WHERE project_id='owner/browser' AND task_type='search'`)
	must(refresh.Execute(ctx))
	if failedTask != scalar(`SELECT to_jsonb(t)::text FROM project_tasks t WHERE project_id='owner/browser' AND task_type='search'`) ||
		lastGood != scalar(`SELECT to_jsonb(d)::text FROM project_search_documents d WHERE project_id='owner/browser'`) {
		t.Fatal("scan reset failure backoff or lost the last good vector")
	}
	embed.fail = false
	n, err = index.Execute(ctx)
	must(err)
	if n != 0 || len(embed.batches) != 4 {
		t.Fatal("failed request retried before its backoff expired")
	}
	exec(`UPDATE project_tasks SET next_run_at=now() WHERE project_id='owner/browser' AND task_type='search'`)
	n, err = index.Execute(ctx)
	must(err)
	if n != 1 || len(embed.batches) != 5 || scalar(`SELECT failure_count::text FROM project_tasks WHERE project_id='owner/browser' AND task_type='search'`) != "0" {
		t.Fatal("failed task did not recover", n, embed.batches)
	}
}
