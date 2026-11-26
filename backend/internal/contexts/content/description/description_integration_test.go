package description

import (
	projecttasksdb "gitdaily/api/internal/process/projecttasks/adapters/postgres"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"

	postgres "gitdaily/api/internal/contexts/content/description/adapters/postgres"

	application "gitdaily/api/internal/contexts/content/description/application"
	"gitdaily/api/internal/testutil"
	"testing"
)

func TestDescriptionPublicationUsesCurrentInputsAndPreservesManualText(t *testing.T) {
	ctx, db := testutil.Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string) { t.Helper(); must(db.WithContext(ctx).Exec(q).Error) }
	exec(`INSERT INTO projects(visibility,id,github_name,synced_at) VALUES('public','owner/one','one',now()),('public','owner/waiting','waiting',NULL)`)
	r := postgres.NewRepository(db)
	claim := func() application.DescriptionJob {
		t.Helper()
		jobs, err := r.ClaimDescriptionJobs(ctx, 20)
		must(err)
		if len(jobs) != 1 || jobs[0].ProjectID != "owner/one" {
			t.Fatalf("unexpected jobs: %+v", jobs)
		}
		return jobs[0]
	}
	old := claim()
	exec(`UPDATE projects SET topics=ARRAY['new-purpose'] WHERE id='owner/one'`)
	written, err := r.MarkDescriptionReady(ctx, old, "已经过期的简介")
	must(err)
	if written {
		t.Fatal("published description from obsolete inputs")
	}
	current := claim()
	if len(current.Topics) != 1 || current.Topics[0] != "new-purpose" {
		t.Fatal(current)
	}
	exec(`UPDATE projects SET description='人工确认的简介' WHERE id='owner/one'`)
	written, err = r.MarkDescriptionReady(ctx, current, "不应覆盖的简介")
	must(err)
	if written {
		t.Fatal("overwrote a manual description")
	}
	must(projecttasksdb.NewRepository(db).Request(ctx, "owner/one", projecttasksapp.Description))
	jobs, err := r.ClaimDescriptionJobs(ctx, 20)
	must(err)
	if len(jobs) != 0 {
		t.Fatal("nonempty descriptions must not be claimed", jobs)
	}
	exec(`UPDATE projects SET description='' WHERE id='owner/one'`)
	job := claim()
	written, err = r.MarkDescriptionReady(ctx, job, "MCP开发工具")
	must(err)
	if !written {
		t.Fatal("valid empty description was not filled")
	}
	var value string
	must(db.Raw(`SELECT description FROM projects WHERE id='owner/one'`).Scan(&value).Error)
	if value != "MCP开发工具" {
		t.Fatal(value)
	}
	tasks, err := projecttasksdb.NewRepository(db).List(ctx, "owner/one")
	must(err)
	for _, task := range tasks {
		if task.Kind == projecttasksapp.Description && (task.Status != "ready" || task.NextRunAt != nil || task.LeaseUntil != nil) {
			t.Fatal(task)
		}
		if task.Kind == projecttasksapp.Search && (task.Status != "ready" || task.NextRunAt != nil) {
			t.Fatal(task)
		}
	}
}

func TestDescriptionReconcilesInputHashWeeklyAndFencesChangedInputs(t *testing.T) {
	ctx, db := testutil.Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string) { t.Helper(); must(db.WithContext(ctx).Exec(q).Error) }
	exec(`INSERT INTO projects(visibility,id,github_name,github_description,topics,synced_at,description) VALUES('public','owner/hash','hash','Original purpose',ARRAY['tool'],now(),'原有简介')`)
	r := postgres.NewRepository(db)
	// First scan establishes a baseline and preserves the existing description.
	must(r.ReconcileDescriptionInputs(ctx))
	var hash string
	must(db.Raw(`SELECT input_hash FROM project_tasks WHERE project_id='owner/hash' AND task_type='description'`).Scan(&hash).Error)
	if hash != postgres.DescriptionInputHash("hash", "Original purpose", []string{"tool"}) {
		t.Fatal("wrong baseline hash", hash)
	}
	var seq int64
	must(db.Raw(`SELECT requested_seq FROM project_tasks WHERE project_id='owner/hash' AND task_type='description'`).Scan(&seq).Error)
	exec(`UPDATE projects SET github_description='Changed purpose' WHERE id='owner/hash'`)
	var afterUpdate int64
	must(db.Raw(`SELECT requested_seq FROM project_tasks WHERE project_id='owner/hash' AND task_type='description'`).Scan(&afterUpdate).Error)
	if afterUpdate != seq {
		t.Fatal("metadata update triggered description before weekly scan")
	}
	must(r.ReconcileDescriptionInputs(ctx))
	var status string
	must(db.Raw(`SELECT status,input_hash FROM project_tasks WHERE project_id='owner/hash' AND task_type='description'`).Row().Scan(&status, &hash))
	if status != "pending" || hash != postgres.DescriptionInputHash("hash", "Changed purpose", []string{"tool"}) {
		t.Fatal(status, hash)
	}
	jobs, err := r.ClaimDescriptionJobs(ctx, 1)
	must(err)
	if len(jobs) != 1 {
		t.Fatal("changed input was not claimed")
	}
	exec(`UPDATE projects SET topics=ARRAY['new-tool'] WHERE id='owner/hash'`)
	written, err := r.MarkDescriptionReady(ctx, jobs[0], "不应覆盖旧输入")
	must(err)
	if written {
		t.Fatal("stale input was published")
	}
	must(db.Raw(`SELECT status FROM project_tasks WHERE project_id='owner/hash' AND task_type='description'`).Scan(&status).Error)
	if status != "pending" {
		t.Fatal("changed input was not requeued", status)
	}
	var description string
	must(db.Raw(`SELECT description FROM projects WHERE id='owner/hash'`).Scan(&description).Error)
	if description != "原有简介" {
		t.Fatal("stale generation changed existing description", description)
	}
}

func TestNewProjectQueuesDescriptionWhenMetadataFirstCompletes(t *testing.T) {
	ctx, db := testutil.Database(t)
	if err := db.WithContext(ctx).Exec(`INSERT INTO projects(visibility,id,github_name) VALUES('public','owner/new-description','new-description')`).Error; err != nil {
		t.Fatal(err)
	}
	var status string
	if err := db.Raw(`SELECT status FROM project_tasks WHERE project_id='owner/new-description' AND task_type='description'`).Scan(&status).Error; err != nil {
		t.Fatal(err)
	}
	if status != "ready" {
		t.Fatalf("description should wait for complete metadata, got %s", status)
	}
	if err := db.WithContext(ctx).Exec(`UPDATE projects SET github_name='new-description',github_description='A new project',synced_at=now() WHERE id='owner/new-description'`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Raw(`SELECT status FROM project_tasks WHERE project_id='owner/new-description' AND task_type='description'`).Scan(&status).Error; err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("metadata completion did not enqueue description, got %s", status)
	}
}
