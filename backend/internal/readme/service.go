package readme

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"gitdaily/api/internal/projects"
)

type Service struct {
	store         Store
	projects      ProjectReader
	github        GitHubReader
	batchSize     int32
	checkInterval time.Duration
	now           func() time.Time
}

func NewService(store Store, githubReader GitHubReader, projectStore ProjectReader) *Service {
	return &Service{store: store, github: githubReader, projects: projectStore, batchSize: 50, checkInterval: 7 * 24 * time.Hour, now: time.Now}
}

func (s *Service) Configure(batchSize int32, checkInterval time.Duration) {
	s.batchSize, s.checkInterval = batchSize, checkInterval
}

func (s *Service) Detail(ctx context.Context, id string) (DetailResponse, error) {
	if !projectIDPattern.MatchString(id) {
		return DetailResponse{}, ErrInvalidProjectID
	}
	project, err := s.projects.GetProject(ctx, id)
	if errors.Is(err, projects.ErrNotFound) {
		return DetailResponse{}, ErrProjectNotFound
	}
	if err != nil {
		return DetailResponse{}, err
	}
	readme, status, err := s.store.ReadDetail(ctx, project.ID)
	if err != nil {
		return DetailResponse{}, fmt.Errorf("%w: %v", ErrReadmeUnavailable, err)
	}
	return DetailResponse{Project: project, Readme: readme, ReadmeStatus: status}, nil
}

func (s *Service) Media(ctx context.Context, id string) (MediaResponse, error) {
	if !projectIDPattern.MatchString(id) {
		return MediaResponse{}, ErrInvalidProjectID
	}
	items, err := s.store.ReadMedia(ctx, id)
	return MediaResponse{Media: items}, err
}

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
