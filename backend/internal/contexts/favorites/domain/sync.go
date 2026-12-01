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

// SyncPlan is the outcome of merging a Star-list snapshot with local projects.
// Revocations refresh already-cataloged projects so their public access is
// withdrawn; Favorites is the public membership to upsert, in Star-list order.
type SyncPlan struct {
	Revocations []Star
	Favorites   []Favorite
}

// PlanSync applies the sync merge rules: only public stars become favorites;
// private/internal stars revoke catalog access instead; a known GitHub numeric
// identity wins over a case-insensitive path match, so renamed repositories
// keep their stable project ID. Unresolved public stars must be imported.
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
		switch {
		case star.Visibility.IsPublic():
			id := byGitHubID[star.GitHubID]
			if id == "" {
				id = byPath[strings.ToLower(star.Path)]
			}
			plan.Favorites = append(plan.Favorites, Favorite{ProjectID: id, Star: star})
		case star.Visibility.RevokesPublicAccess():
			plan.Revocations = append(plan.Revocations, star)
		}
	}
	return plan
}
