package favorites

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projects"
)

type Store interface {
	List(context.Context, string) ([]string, error)
	Add(context.Context, string, string) error
	Remove(context.Context, string, string) error
}

type ProjectReader interface {
	ProjectsByIDs(context.Context, []string) ([]projects.Project, error)
}

type SyncStore interface {
	GitHubPath(context.Context, string) (string, error)
	AddSynced(context.Context, string, string, time.Time) error
	RemoveMissing(context.Context, string, time.Time) error
	FindProject(context.Context, int64, string) (string, error)
	InsertProject(context.Context, github.Repository) error
}

type StarOperations interface {
	Add(context.Context, string, string) error
	Remove(context.Context, string, string) error
	Lock() func()
	List(context.Context, string) ([]github.StarredRepository, error)
	UserIDs(context.Context) ([]string, error)
}

type ProjectWriter interface {
	Save(context.Context, string, github.Repository) error
}

type ProjectInvalidator interface{ Invalidate(context.Context) error }
