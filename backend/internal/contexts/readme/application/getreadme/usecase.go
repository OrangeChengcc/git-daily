package getreadme

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

var (
	ErrInvalidProjectID  = errors.New("invalid project ID")
	ErrProjectNotFound   = errors.New("project not found")
	ErrReadmeUnavailable = errors.New("README unavailable")
)

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

type Store interface {
	ReadDetail(context.Context, string, DetailOptions) (*ReadmeDetail, string, error)
}

type ProjectReader interface {
	GetProject(context.Context, string) (catalogapi.Project, error)
}

type UseCase struct {
	store    Store
	projects ProjectReader
}

func New(store Store, projects ProjectReader) *UseCase {
	return &UseCase{store: store, projects: projects}
}

type DetailResult struct {
	Project      catalogapi.Project
	Readme       *ReadmeDetail
	ReadmeStatus string
	HTMLOnly     bool
}

type DetailOptions struct {
	HTMLOnly bool
}

type ReadmeDetail struct {
	Content     string
	HTML        *string
	SourceURL   string
	CommitSHA   string
	ContentHash string
	FetchedAt   time.Time
}

func (u *UseCase) Detail(ctx context.Context, id string, options DetailOptions) (DetailResult, error) {
	if !projectIDPattern.MatchString(id) {
		return DetailResult{}, ErrInvalidProjectID
	}
	project, err := u.projects.GetProject(ctx, id)
	if errors.Is(err, catalogapi.ErrNotFound) {
		return DetailResult{}, ErrProjectNotFound
	}
	if err != nil {
		return DetailResult{}, err
	}
	readme, status, err := u.store.ReadDetail(ctx, project.ID, options)
	if err != nil {
		return DetailResult{}, fmt.Errorf("%w: %v", ErrReadmeUnavailable, err)
	}
	return DetailResult{Project: project, Readme: readme, ReadmeStatus: status, HTMLOnly: options.HTMLOnly}, nil
}
