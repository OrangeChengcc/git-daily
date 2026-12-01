package favorites

import (
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"gitdaily/api/internal/shared/github"

	postgres "gitdaily/api/internal/contexts/favorites/adapters/outbound/postgres"

	"gitdaily/api/internal/contexts/favorites/application/listfavorites"
	"gitdaily/api/internal/contexts/favorites/application/syncfavorites"
	"gitdaily/api/internal/testutil"
	"testing"
	"time"
)

func TestFavoriteProjectsCatalogIntegration(t *testing.T) {
	ctx, db := testutil.Database(t)
	alice, bob := "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
	if err := db.Exec(`INSERT INTO users(id,github_id,github_login,registration_number) VALUES (?,1,'alice',1),(?,2,'bob',2)`, alice, bob).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"saved/older", "saved/newer", "other/project"} {
		if err := db.Exec(`INSERT INTO projects(visibility,id,description) VALUES('public',?, '收藏资料')`, id).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := postgres.NewRepository(db)
	if err := repo.AddSynced(ctx, alice, "saved/older", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddSynced(ctx, alice, "saved/newer", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddSynced(ctx, bob, "other/project", time.Now()); err != nil {
		t.Fatal(err)
	}
	service := listfavorites.New(repo, projectsdb.NewRepository(db, projecttasksdb.NewStore))
	result, err := service.ListProjects(ctx, alice)
	if err != nil || len(result.Projects) != 2 || result.Projects[0].ID != "saved/newer" || result.Projects[1].ID != "saved/older" || result.Projects[0].Description != "收藏资料" {
		t.Fatal("favorite project scope, order or catalog hydration failed", result, err)
	}
}

func TestBatchFavoriteSyncRepository(t *testing.T) {
	ctx, db := testutil.Database(t)
	userID := "00000000-0000-4000-8000-000000000003"
	if err := db.Exec(`INSERT INTO users(id,github_id,github_login,registration_number) VALUES (?,3,'batch',3)`, userID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO projects(visibility,id,github_id,github_full_name) VALUES('public','batch/one',101,'batch/one'),('public','batch/two',102,'batch/two')`).Error; err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewRepository(db)
	items := []favoritesapi.StarredRepository{
		{Repository: github.Repository{ID: 101, FullName: "batch/one"}, StarredAt: time.Now().Add(-time.Hour)},
		{Repository: github.Repository{ID: 102, FullName: "batch/two"}, StarredAt: time.Now()},
	}
	resolved, err := repo.FindProjects(ctx, items)
	if err != nil || len(resolved) != 2 {
		t.Fatal("batch project resolution failed", resolved, err)
	}
	if err := repo.AddSyncedBatch(ctx, userID, []syncfavorites.SyncedFavorite{{ProjectID: "batch/one", StarredAt: items[0].StarredAt}, {ProjectID: "batch/two", StarredAt: items[1].StarredAt}}); err != nil {
		t.Fatal("batch favorite upsert failed", err)
	}
	var count int64
	if err := db.Table("user_favorites").Where("user_id = ?", userID).Count(&count).Error; err != nil || count != 2 {
		t.Fatal("batch favorite rows missing", count, err)
	}
}
