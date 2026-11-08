package readme

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/projecttasks"
)

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type ProjectReader interface {
	GetProject(context.Context, string) (projects.Project, error)
}

type Store interface {
	ReadDetail(context.Context, string, DetailOptions) (*ReadmeDetail, string, error)
	ReadMedia(context.Context, string) ([]MediaItem, error)
	TryLock(context.Context, int32) (func(), bool, error)
	RenderCandidates(context.Context) ([]RenderCandidate, error)
	SaveRender(context.Context, RenderCandidate, string) error
	Candidates(context.Context, time.Time, int32, bool) ([]SyncCandidate, error)
	CompleteClaim(context.Context, SyncCandidate, string, time.Time, time.Time) error
	Release(context.Context, []projecttasks.Claim) error
	FailClaim(context.Context, SyncCandidate, time.Time, string) error
	SaveClaimed(context.Context, SyncCandidate, string, string, string, string, time.Time, time.Time) error
}
