package domain

import (
	"testing"
	"time"

	"gitdaily/api/internal/shared/github"
)

func TestPlanSyncPartitionsByVisibility(t *testing.T) {
	stars := []Star{
		{GitHubID: 1, Path: "owner/public", Visibility: github.Public},
		{GitHubID: 2, Path: "owner/private", Visibility: github.Private},
		{GitHubID: 3, Path: "owner/internal", Visibility: github.Internal},
		{GitHubID: 4, Path: "owner/unknown", Visibility: ""},
	}
	plan := PlanSync(stars, nil)
	if len(plan.Revocations) != 2 || plan.Revocations[0].GitHubID != 2 || plan.Revocations[1].GitHubID != 3 {
		t.Fatalf("private/internal stars must revoke, unknown must not: %+v", plan.Revocations)
	}
	if len(plan.Favorites) != 1 || plan.Favorites[0].ProjectID != "" || plan.Favorites[0].Star.GitHubID != 1 {
		t.Fatalf("unresolved public star must be marked for import: %+v", plan.Favorites)
	}
}

func TestPlanSyncPrefersGitHubIDOverPath(t *testing.T) {
	starredAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stars := []Star{
		{GitHubID: 42, Path: "owner/renamed", Visibility: github.Public, StarredAt: starredAt},
		{GitHubID: 7, Path: "Owner/Legacy", Visibility: github.Public},
	}
	known := []ResolvedProject{
		{GitHubID: 42, Path: "owner/original", ID: "owner/original"},
		{Path: "owner/legacy", ID: "owner/legacy"},
	}
	plan := PlanSync(stars, known)
	if len(plan.Favorites) != 2 || plan.Favorites[0].ProjectID == "" || plan.Favorites[1].ProjectID == "" {
		t.Fatalf("known projects must resolve without imports: %+v", plan)
	}
	if plan.Favorites[0].ProjectID != "owner/original" || !plan.Favorites[0].Star.StarredAt.Equal(starredAt) {
		t.Fatalf("renamed repository must keep its stable ID and star time: %+v", plan.Favorites[0])
	}
	if plan.Favorites[1].ProjectID != "owner/legacy" {
		t.Fatalf("path match must ignore case: %+v", plan.Favorites[1])
	}
}

func TestPlanSyncKeepsStarListOrder(t *testing.T) {
	stars := []Star{
		{GitHubID: 1, Path: "owner/known", Visibility: github.Public},
		{GitHubID: 2, Path: "owner/new", Visibility: github.Public},
		{GitHubID: 3, Path: "owner/other", Visibility: github.Public},
	}
	known := []ResolvedProject{
		{GitHubID: 1, Path: "owner/known", ID: "owner/known"},
		{GitHubID: 3, Path: "owner/other", ID: "owner/other"},
	}
	plan := PlanSync(stars, known)
	var order []string
	for _, favorite := range plan.Favorites {
		if favorite.ProjectID != "" {
			order = append(order, favorite.ProjectID)
		} else {
			order = append(order, favorite.Star.Path)
		}
	}
	if len(order) != 3 || order[0] != "owner/known" || order[1] != "owner/new" || order[2] != "owner/other" {
		t.Fatalf("resolved favorites must keep Star-list order: %v", order)
	}
}
