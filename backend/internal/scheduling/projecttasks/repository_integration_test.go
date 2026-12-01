package projecttasks

import (
	"context"
	"fmt"
	postgres "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	taskcontracts "gitdaily/api/internal/scheduling/projecttasks/contracts"
	"gitdaily/api/internal/testutil"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func taskDatabase(t *testing.T) (context.Context, *pgxpool.Pool, *goose.Provider) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL; isolated schema only")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("gitdaily_tasks_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer admin.Close()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ", public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	db := stdlib.OpenDB(*cfg.ConnConfig)
	t.Cleanup(func() { _ = db.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	return ctx, pool, provider
}

func TestUnifiedTaskMigrationAndTriggers(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string) { t.Helper(); _, err := pool.Exec(ctx, q); must(err) }
	scalar := func(q string) string { t.Helper(); var v string; must(pool.QueryRow(ctx, q).Scan(&v)); return v }
	_, err := migrations.UpTo(ctx, 29)
	must(err)
	exec(`INSERT INTO projects(visibility,id,github_name,synced_at,stars) VALUES('public','owner/old','old',now(),100);
 UPDATE project_sync_state SET failure_count=2,next_check_at='2027-01-01' WHERE project_id='owner/old';
 UPDATE project_readme_sync_state SET status='missing',last_checked_at=now() WHERE project_id='owner/old';
 INSERT INTO project_enrichments(project_id,description) VALUES('owner/old','原有中文简介');`)
	_, err = migrations.UpTo(ctx, 30)
	must(err)
	if scalar(`SELECT count(*)::text FROM project_tasks WHERE project_id='owner/old'`) != "4" {
		t.Fatal("missing migrated tasks")
	}
	if scalar(`SELECT description FROM project_enrichments WHERE project_id='owner/old'`) != "原有中文简介" {
		t.Fatal("introduction lost")
	}
	if scalar(`SELECT (failure_count=2 AND next_run_at='2027-01-01')::text FROM project_tasks WHERE task_type='metadata'`) != "true" {
		t.Fatal("schedule lost")
	}
	if scalar(`SELECT last_result FROM project_tasks WHERE task_type='readme'`) != "missing" {
		t.Fatal("missing outcome lost")
	}
	if scalar(`SELECT count(*)::text FROM information_schema.tables WHERE table_schema=current_schema() AND table_name IN ('project_sync_state','project_readme_sync_state','project_search_index_jobs')`) != "0" {
		t.Fatal("retired queues remain")
	}
	exec(`INSERT INTO projects(visibility,id,github_name) VALUES('public','owner/new','new')`)
	if scalar(`SELECT count(*)::text FROM project_tasks WHERE project_id='owner/new'`) != "4" {
		t.Fatal("new project not scheduled")
	}
	exec(`UPDATE projects SET synced_at=now() WHERE id='owner/new'`)
	if scalar(`SELECT status FROM project_tasks WHERE project_id='owner/new' AND task_type='description'`) != "pending" {
		t.Fatal("metadata did not trigger description")
	}
	before := scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`)
	exec(`UPDATE projects SET stars=999 WHERE id='owner/new'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) != before {
		t.Fatal("star update triggered embedding")
	}
	exec(`UPDATE projects SET github_description='New purpose' WHERE id='owner/new'`)
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) == before {
		t.Fatal("description update not scheduled")
	}
	// Requests and the content write roll back together.
	before = scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`)
	tx, err := pool.Begin(ctx)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE projects SET github_description='Rollback' WHERE id='owner/new'`)
	must(err)
	must(tx.Rollback(ctx))
	if scalar(`SELECT requested_seq::text FROM project_tasks WHERE project_id='owner/new' AND task_type='search'`) != before {
		t.Fatal("rolled-back write scheduled work")
	}
	_, err = migrations.DownTo(ctx, 29)
	must(err)
	if scalar(`SELECT description FROM project_enrichments WHERE project_id='owner/old'`) != "原有中文简介" {
		t.Fatal("downgrade lost content")
	}
	_, err = migrations.UpTo(ctx, 30)
	must(err)
	exec(`DELETE FROM projects WHERE id='owner/new'`)
	if scalar(`SELECT count(*)::text FROM project_tasks WHERE project_id='owner/new'`) != "0" {
		t.Fatal("tasks not cascaded")
	}
}

func TestClaimsAreFencedAndNewRequestsSurvive(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(visibility,id,github_name) SELECT 'public', 'owner/repo'||i,'repo'||i FROM generate_series(1,20)i`)
	r := postgres.NewRepository(testutil.GORM(t, pool))
	var wg sync.WaitGroup
	var mu sync.Mutex
	claims := []taskcontracts.Claim{}
	errs := []error{}
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, err := r.Claim(ctx, taskcontracts.Metadata, time.Now(), 10, false)
			mu.Lock()
			defer mu.Unlock()
			claims = append(claims, rows...)
			if err != nil {
				errs = append(errs, err)
			}
		}()
	}
	wg.Wait()
	if len(errs) > 0 || len(claims) != 20 {
		t.Fatal("concurrent claim", len(claims), errs)
	}
	seen := map[string]bool{}
	for _, c := range claims {
		if seen[c.ProjectID] {
			t.Fatal("duplicate claim", c)
		}
		seen[c.ProjectID] = true
	}
	old := claims[0]
	if err := r.Request(ctx, old.ProjectID, taskcontracts.Metadata); err != nil {
		t.Fatal(err)
	}
	if err := r.Complete(ctx, old, taskcontracts.Completion{Result: "ready"}); err != nil {
		t.Fatal(err)
	}
	rows, err := r.Claim(ctx, taskcontracts.Metadata, time.Now(), 1, false)
	if err != nil || len(rows) != 1 {
		t.Fatal("new request lost", rows, err)
	}
	current := rows[0]
	if current.ProjectID != old.ProjectID || current.Token <= old.Token {
		t.Fatal("wrong claim", current)
	}
	if err := r.Complete(ctx, old, taskcontracts.Completion{Result: "stale"}); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM project_tasks WHERE project_id=$1 AND task_type='metadata'`, old.ProjectID).Scan(&status); err != nil || status != "processing" {
		t.Fatal("old worker completed newer claim", status, err)
	}
	exec(fmt.Sprintf(`UPDATE project_tasks SET lease_until=now()-interval '1 second' WHERE project_id='%s' AND task_type='metadata'`, current.ProjectID))
	rows, err = r.Claim(ctx, taskcontracts.Metadata, time.Now(), 1, false)
	if err != nil || len(rows) != 1 || rows[0].Token <= current.Token {
		t.Fatal("lease recovery", rows, err)
	}
	db := testutil.GORM(t, pool)
	tx := db.WithContext(ctx).Begin()
	defer tx.Rollback()
	owned, err := postgres.NewRepository(tx).Lock(ctx, current)
	if err != nil || owned {
		t.Fatal("expired claim still owns publication", owned, err)
	}
	if err := r.Release(ctx, claims[1:]); err != nil {
		t.Fatal(err)
	}
	if err := r.Request(ctx, rows[0].ProjectID, taskcontracts.Metadata); err != nil {
		t.Fatal(err)
	}
	if err := r.Fail(ctx, rows[0], time.Now().Add(time.Hour), "old input failed"); err != nil {
		t.Fatal(err)
	}
	var pending bool
	if err := pool.QueryRow(ctx, `SELECT status='pending' AND next_run_at<=now() FROM project_tasks WHERE project_id=$1 AND task_type='metadata'`, rows[0].ProjectID).Scan(&pending); err != nil || !pending {
		t.Fatal("new request was held behind an older failure", pending, err)
	}
	initial, err := r.Claim(ctx, taskcontracts.Readme, time.Now(), 20, true)
	if err != nil || len(initial) != 20 {
		t.Fatal(initial, err)
	}
	if err := r.Release(ctx, initial); err != nil {
		t.Fatal(err)
	}
	resumed, err := r.Claim(ctx, taskcontracts.Readme, time.Now(), 20, true)
	if err != nil || len(resumed) != 20 {
		t.Fatal("released initial work cannot be resumed", len(resumed), err)
	}
}

func TestContentChangesWaitForSearchScanAndPreserveDescriptionTasks(t *testing.T) {
	ctx, db := testutil.Database(t)
	exec := func(q string) {
		t.Helper()
		if err := db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	seq := func() int64 {
		t.Helper()
		var n int64
		if err := db.Raw(`SELECT requested_seq FROM project_tasks WHERE project_id='owner/content' AND task_type='search'`).Scan(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec(`INSERT INTO projects(visibility,id,github_name,synced_at) VALUES('public','owner/content','content',now())`)
	n := seq()
	exec(`INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES('owner/content','https://example.com/README.md',repeat('a',64),'hello',5,now())`)
	if seq() != n {
		t.Fatal("README publication enqueued search before the daily scan")
	}
	n = seq()
	exec(`UPDATE project_readmes SET fetched_at=now() WHERE project_id='owner/content'`)
	if seq() != n {
		t.Fatal("unchanged README enqueued search")
	}
	exec(`UPDATE project_tasks SET last_result='missing' WHERE project_id='owner/content' AND task_type='readme'`)
	if seq() != n {
		t.Fatal("missing README enqueued search before the daily scan")
	}
	n = seq()
	exec(`DELETE FROM project_readmes WHERE project_id='owner/content'`)
	if seq() != n {
		t.Fatal("README deletion enqueued search before the daily scan")
	}
	exec(`UPDATE projects SET description='项目开发工具' WHERE id='owner/content'`)
	exec(`UPDATE projects SET description='' WHERE id='owner/content'`)
	var pending int64
	if err := db.Raw(`SELECT count(*) FROM project_tasks WHERE project_id='owner/content' AND task_type='description' AND status='pending'`).Scan(&pending).Error; err != nil || pending != 1 {
		t.Fatal("cleared description was not requested again", pending, err)
	}
	exec(`UPDATE projects SET description='项目开发工具' WHERE id='owner/content'`)
	exec(`DELETE FROM projects WHERE id='owner/content'`)
	rows, err := postgres.NewRepository(db).List(ctx, "owner/content")
	if err != nil || len(rows) != 0 {
		t.Fatal("cascade retained tasks", rows, err)
	}
}

func TestRemoveGitHubPauseTablesPreservesTaskState(t *testing.T) {
	ctx, pool, migrations := taskDatabase(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string) { t.Helper(); _, err := pool.Exec(ctx, q); must(err) }
	scalar := func(q string) string { t.Helper(); var v string; must(pool.QueryRow(ctx, q).Scan(&v)); return v }
	_, err := migrations.UpTo(ctx, 31)
	must(err)
	exec(`INSERT INTO projects(visibility,id,description) VALUES('public','owner/kept','保留项目简介');
 UPDATE project_tasks SET failure_count=2,last_error='previous failure',next_run_at='2027-01-01' WHERE project_id='owner/kept' AND task_type='readme';
 UPDATE github_api_sync_control SET paused_until=now()+interval '1 hour';
 UPDATE readme_sync_control SET paused_until=now()+interval '1 hour'`)
	// input_hash is added after this migration point and is NULL for the
	// fixture; exclude that additive field from the state comparison.
	before := scalar(`SELECT jsonb_agg(to_jsonb(t) - 'input_hash' ORDER BY project_id,task_type)::text FROM project_tasks t`)
	_, err = migrations.Up(ctx)
	must(err)
	if scalar(`SELECT count(*)::text FROM information_schema.tables WHERE table_schema=current_schema() AND table_name IN ('github_api_sync_control','readme_sync_control')`) != "0" {
		t.Fatal("pause tables remain")
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(t) - 'input_hash' ORDER BY project_id,task_type)::text FROM project_tasks t`) != before {
		t.Fatal("removing pause tables modified tasks")
	}
	if scalar(`SELECT description FROM projects WHERE id='owner/kept'`) != "保留项目简介" {
		t.Fatal("project content changed")
	}
	_, err = migrations.DownTo(ctx, 31)
	must(err)
	if scalar(`SELECT (paused_until IS NULL)::text FROM github_api_sync_control`) != "true" {
		t.Fatal("downgrade must start without a saved pause")
	}
	_, err = migrations.Up(ctx)
	must(err)
	if scalar(`SELECT jsonb_agg(to_jsonb(t) - 'input_hash' ORDER BY project_id,task_type)::text FROM project_tasks t`) != before {
		t.Fatal("downgrade/re-upgrade modified tasks")
	}
}
