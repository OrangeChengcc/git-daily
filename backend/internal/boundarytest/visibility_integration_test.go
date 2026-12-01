package boundarytest

import (
	"errors"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	readmedb "gitdaily/api/internal/contexts/readme/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/readme/adapters/outbound/renderer"
	searchdb "gitdaily/api/internal/contexts/search/adapters/outbound/postgres"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	taskcontracts "gitdaily/api/internal/scheduling/projecttasks/contracts"
	"gitdaily/api/internal/testutil"
	"strings"
	"testing"
	"time"
)

func TestVisibilityRevokesContentAndOutstandingClaims(t *testing.T) {
	ctx, db := testutil.Database(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(id,visibility,github_description,synced_at) VALUES
 ('audit/public','public','securityneedle',now()),('audit/private','private','securityneedle',now()),
 ('audit/internal','internal','securityneedle',now()),('audit/unknown',NULL,'securityneedle',now())`)
	catalog := projectsdb.NewRepository(db, projecttasksdb.NewStore)
	list, err := catalog.ListProjects(ctx)
	if err != nil || len(list) != 1 || list[0].Project.ID != "audit/public" {
		t.Fatal("public list boundary", list, err)
	}
	for _, id := range []string{"audit/private", "audit/internal", "audit/unknown"} {
		if _, err := catalog.GetProject(ctx, id); !errors.Is(err, catalogapi.ErrNotFound) {
			t.Fatal("hidden detail", id, err)
		}
	}
	index := searchdb.NewRepository(db, projecttasksdb.NewStore)
	hits, err := index.Keywords(ctx, "securityneedle")
	if err != nil || len(hits) != 1 {
		t.Fatal("keyword boundary", hits, err)
	}
	sources, err := index.Sources(ctx)
	if err != nil || len(sources) != 1 {
		t.Fatal("external model boundary", sources, err)
	}
	reads := readmedb.NewRepository(db, renderer.New(), projecttasksdb.NewStore)
	if err := reads.Save(ctx, "audit/public", "https://github.com/audit/public/blob/main/README.md", "", strings.Repeat("a", 64), "# secret README"); err != nil {
		t.Fatal(err)
	}
	tasks := projecttasksdb.NewRepository(db)
	claims, err := tasks.Claim(ctx, taskcontracts.Readme, time.Now().Add(time.Hour), 20, false)
	if err != nil || len(claims) != 1 {
		t.Fatal("only public tasks can be claimed", claims, err)
	}
	exec("UPDATE projects SET visibility='private' WHERE id='audit/public'")
	for _, table := range []string{"project_readmes", "project_readme_renders", "project_search_documents"} {
		var count int64
		if err := db.Table(table).Where("project_id=?", "audit/public").Count(&count).Error; err != nil || count != 0 {
			t.Fatal("revocation cleanup", table, count, err)
		}
	}
	owned, err := tasks.Lock(ctx, claims[0])
	if err != nil || owned {
		t.Fatal("old task lease survived revocation", err)
	}
	if err := reads.Save(ctx, "audit/public", "https://github.com/audit/public/blob/main/README.md", "", strings.Repeat("b", 64), "stale in-flight content"); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Table("project_readmes").Count(&count)
	if count != 0 {
		t.Fatal("stale worker republished private content")
	}
	// The DB boundary also protects direct writes from an old application version.
	exec(`INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at) VALUES ('audit/private','https://github.com/audit/private','old','private content',15,now())`)
	db.Table("project_readmes").Count(&count)
	if count != 0 {
		t.Fatal("DB accepted a nonpublic snapshot")
	}
	exec("UPDATE projects SET visibility='public' WHERE id='audit/public'")
	claims, err = tasks.Claim(ctx, taskcontracts.Readme, time.Now().Add(time.Hour), 20, false)
	if err != nil || len(claims) != 1 {
		t.Fatal("public transition must request a fresh snapshot", claims, err)
	}
}
