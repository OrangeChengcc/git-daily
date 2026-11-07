package description

import (
	"testing"
	"time"

	"gitdaily/api/internal/projecttasks"
	"gitdaily/api/internal/testutil"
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
	exec(`INSERT INTO projects(id,github_name,synced_at) VALUES('owner/one','one',now()),('owner/waiting','waiting',NULL)`)
	r := NewRepository(db)
	claim := func() DescriptionJob {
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
	must(projecttasks.NewRepository(db).Request(ctx, "owner/one", projecttasks.Description))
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
	tasks, err := projecttasks.NewRepository(db).List(ctx, "owner/one")
	must(err)
	for _, task := range tasks {
		if task.Kind == projecttasks.Description && (task.Status != "ready" || task.NextRunAt != nil || task.LeaseUntil != nil) {
			t.Fatal(task)
		}
		if task.Kind == projecttasks.Search && (task.Status != "pending" || task.NextRunAt == nil || task.NextRunAt.After(time.Now().Add(time.Minute))) {
			t.Fatal(task)
		}
	}
}
