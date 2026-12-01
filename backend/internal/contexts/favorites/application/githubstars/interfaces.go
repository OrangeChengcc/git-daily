package githubstars

import (
	"context"

	"gitdaily/api/internal/contracts/github"
)

type Client interface {
	Star(context.Context, string, string) error
	Unstar(context.Context, string, string) error
	IsStarred(context.Context, string, string) (bool, error)
	ListStarred(context.Context, string) ([]github.StarredRepository, error)
}
