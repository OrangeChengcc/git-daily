package importproject

import (
	"context"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contexts/catalog/domain"
	"gitdaily/api/internal/contracts/github"
)

type Existing struct {
	ID       string
	GitHubID *int64
}

type Result = catalogapi.ImportResult

type Store interface {
	Import(context.Context, github.Repository, func(Existing) (string, error)) (Result, error)
}

type UseCase struct {
	store Store
}

func New(store Store) *UseCase {
	return &UseCase{store: store}
}

func (u *UseCase) Execute(ctx context.Context, repo github.Repository) (Result, error) {
	candidate := domain.ImportCandidate{
		GitHubID: repo.ID, Name: repo.Name, FullName: repo.FullName, Visibility: repo.Visibility,
		Stars: repo.Stars, Forks: repo.Forks, Subscribers: repo.SubscribersCount,
	}
	if err := candidate.ValidateMetadata(); err != nil {
		return Result{}, err
	}
	return u.store.Import(ctx, repo, func(existing Existing) (string, error) {
		return candidate.ResolveID(existing.ID, existing.GitHubID)
	})
}
