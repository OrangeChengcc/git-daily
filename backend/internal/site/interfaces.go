package site

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
)

type RepositorySource interface {
	GetRepository(context.Context, string) (github.Repository, error)
}

type RepositoryStars interface {
	IsStarred(context.Context, string, string) (bool, error)
	Add(context.Context, string, string) error
}

type RepositoryInvalidator interface {
	Invalidate(context.Context) error
}

type RepositoryCache interface {
	Revision(context.Context) string
	Load(context.Context, time.Time) (RepositoryResponse, string, bool)
	Save(context.Context, RepositoryResponse, string)
	Invalidate(context.Context) error
}
