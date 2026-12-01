// Package domain owns the merge rules for reconciling local favorites with the
// user's GitHub Star list. It decides membership only; storage and GitHub
// access stay in application and adapters.
package domain

import (
	"strings"
	"time"

	"gitdaily/api/internal/shared/github"
)

// Star is one entry of the user's GitHub Star list.
type Star struct {
	GitHubID   int64
	Path       string
	Visibility github.Visibility
	StarredAt  time.Time
}

// ResolvedProject links a known GitHub identity to the stable local project ID.
type ResolvedProject struct {
	GitHubID int64
	Path     string
	ID       string
}

// Favorite is one public star in the merged membership. An empty ProjectID
// marks a star missing from the catalog that must be imported first.
type Favorite struct {
	ProjectID string
	Star      Star
}

// SyncPlan is the public membership to upsert, in Star-list order. Catalog
// access for non-public stars is withdrawn separately by the synchronization
// use case, so it is not part of this membership plan.
type SyncPlan struct {
	Favorites []Favorite
}

// PlanSync applies the sync merge rules: only public stars become favorites;
// private/internal/unknown stars never become favorites here. A known GitHub
// numeric identity wins over a case-insensitive path match, so renamed
// repositories keep their stable project ID. Unresolved public stars must be
// imported.
func PlanSync(stars []Star, known []ResolvedProject) SyncPlan {
	byGitHubID := make(map[int64]string, len(known))
	byPath := make(map[string]string, len(known))
	for _, project := range known {
		if project.GitHubID > 0 {
			byGitHubID[project.GitHubID] = project.ID
		}
		if project.Path != "" {
			byPath[strings.ToLower(project.Path)] = project.ID
		}
	}
	plan := SyncPlan{}
	for _, star := range stars {
		if !star.Visibility.IsPublic() {
			continue
		}
		id := byGitHubID[star.GitHubID]
		if id == "" {
			id = byPath[strings.ToLower(star.Path)]
		}
		plan.Favorites = append(plan.Favorites, Favorite{ProjectID: id, Star: star})
	}
	return plan
}
