package application

import (
	"context"
	"log/slog"
)

type StarService struct {
	stars      RepositoryStars
	repository RepositoryInvalidator
}

func NewStarService(stars RepositoryStars, repository RepositoryInvalidator) *StarService {
	return &StarService{stars: stars, repository: repository}
}

func (s *StarService) Get(ctx context.Context, userID string) (bool, error) {
	return s.stars.IsStarred(ctx, userID, RepositoryID)
}

func (s *StarService) Star(ctx context.Context, userID string) error {
	if err := s.stars.Add(ctx, userID, RepositoryID); err != nil {
		return err
	}
	// A failed cache invalidation must not turn a confirmed GitHub write into failure.
	if s.repository != nil {
		if err := s.repository.Invalidate(ctx); err != nil {
			slog.Warn("site repository cache invalidation failed")
		}
	}
	return nil
}
