package readme

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projects"
)

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type ProjectReader interface {
	GetProject(context.Context, string) (projects.Project, error)
}

type Store interface {
	ReadDetail(context.Context, string) (*ReadmeDetail, string, error)
	ReadMedia(context.Context, string) ([]MediaItem, error)
	TryLock(context.Context, int32) (func(), bool, error)
	RenderCandidates(context.Context) ([]RenderCandidate, error)
	SaveRender(context.Context, RenderCandidate, string) error
	SyncPausedUntil(context.Context) (time.Time, error)
	Candidates(context.Context, time.Time, int32, bool) ([]SyncCandidate, error)
	CompleteCheck(context.Context, string, string, time.Time, time.Time) error
	PauseSync(context.Context, time.Time) error
	FailCheck(context.Context, string, time.Time) error
	SaveChecked(context.Context, string, string, string, string, string, time.Time, time.Time) error
}
