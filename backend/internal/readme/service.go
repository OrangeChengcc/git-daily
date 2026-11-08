package readme

import (
	"context"
	"errors"
	"fmt"
	"gitdaily/api/internal/github"
	"regexp"
	"time"

	"gitdaily/api/internal/projects"
)

type Service struct {
	pause         github.SyncPause
	store         Store
	projects      ProjectReader
	github        GitHubReader
	batchSize     int32
	checkInterval time.Duration
	now           func() time.Time
}

func NewService(store Store, githubReader GitHubReader, projectStore ProjectReader) *Service {
	return &Service{pause: &github.Pause{}, store: store, github: githubReader, projects: projectStore, batchSize: 50, checkInterval: 7 * 24 * time.Hour, now: time.Now}
}

func (s *Service) Configure(batchSize int32, checkInterval time.Duration) {
	s.batchSize, s.checkInterval = batchSize, checkInterval
}

func (s *Service) Detail(ctx context.Context, id string, options DetailOptions) (DetailResult, error) {
	if !projectIDPattern.MatchString(id) {
		return DetailResult{}, ErrInvalidProjectID
	}
	project, err := s.projects.GetProject(ctx, id)
	if errors.Is(err, projects.ErrNotFound) {
		return DetailResult{}, ErrProjectNotFound
	}
	if err != nil {
		return DetailResult{}, err
	}
	readme, status, err := s.store.ReadDetail(ctx, project.ID, options)
	if err != nil {
		return DetailResult{}, fmt.Errorf("%w: %v", ErrReadmeUnavailable, err)
	}
	return DetailResult{Project: project, Readme: readme, ReadmeStatus: status, HTMLOnly: options.HTMLOnly}, nil
}

func (s *Service) Media(ctx context.Context, id string) (MediaResult, error) {
	if !projectIDPattern.MatchString(id) {
		return MediaResult{}, ErrInvalidProjectID
	}
	project, err := s.projects.GetProject(ctx, id)
	if errors.Is(err, projects.ErrNotFound) {
		return MediaResult{}, ErrProjectNotFound
	}
	if err != nil {
		return MediaResult{}, err
	}
	items, err := s.store.ReadMedia(ctx, project.ID)
	return MediaResult{Media: items}, err
}

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// UsePause configures the shared pause before starting background workers.
func (s *Service) UsePause(pause github.SyncPause) {
	if pause != nil {
		s.pause = pause
	}
}
