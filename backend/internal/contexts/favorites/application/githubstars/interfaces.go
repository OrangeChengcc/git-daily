package githubstars

import (
	"context"

	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
)

type Client interface {
	Star(context.Context, string, string) error
	Unstar(context.Context, string, string) error
	IsStarred(context.Context, string, string) (bool, error)
	ListStarred(context.Context, string) ([]favoritesapi.StarredRepository, error)
}
