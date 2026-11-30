package application

import (
	"context"
	"gitdaily/api/internal/contracts/github"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type GitHubReader interface {
	GetREADME(context.Context, string) (github.README, error)
}

type ProjectReader interface {
	GetProject(context.Context, string) (catalogapi.Project, error)
}

type Renderer interface {
	Render(content, sourceURL string) (string, error)
	Version() string
}

type Store interface {
	ReadDetail(context.Context, string, DetailOptions) (*ReadmeDetail, string, error)
	TryLock(context.Context, int32) (func(), bool, error)
	RenderCandidates(context.Context) ([]RenderCandidate, error)
	SaveRender(context.Context, RenderCandidate, string) error
	Candidates(context.Context, time.Time, int32, bool) ([]SyncCandidate, error)
	CompleteClaim(context.Context, SyncCandidate, string, time.Time, time.Time) error
	Release(context.Context, []projecttasksapp.Claim) error
	FailClaim(context.Context, SyncCandidate, time.Time, string) error
	SaveClaimed(context.Context, SyncCandidate, string, string, string, string, time.Time, time.Time) error
}
