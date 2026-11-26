package readme

import (
	"context"
	"errors"
	projectsapp "gitdaily/api/internal/contexts/catalog/projects/application"
	"gitdaily/api/internal/contexts/content/readme/adapters/renderer"

	application "gitdaily/api/internal/contexts/content/readme/application"
	"testing"
)

type queryStore struct {
	application.Store
	readID  string
	options application.DetailOptions
	err     error
}

func (s *queryStore) ReadDetail(_ context.Context, id string, options application.DetailOptions) (*application.ReadmeDetail, string, error) {
	s.readID = id
	s.options = options
	return &application.ReadmeDetail{Content: "saved README"}, "ready", s.err
}

type projectReader struct{ err error }

func (r projectReader) GetProject(context.Context, string) (projectsapp.Project, error) {
	return projectsapp.Project{ID: "stable/repo"}, r.err
}

func TestDetailResolvesCurrentPathToStableProject(t *testing.T) {
	store := &queryStore{}
	service := application.NewService(store, nil, projectReader{}, renderer.RenderHTML)
	result, err := service.Detail(context.Background(), "renamed/repo", application.DetailOptions{})
	if err != nil || store.readID != "stable/repo" || result.Project.ID != "stable/repo" || result.ReadmeStatus != "ready" || result.Readme == nil {
		t.Fatal("README must be read by stable project ID", result, err)
	}
	store.err = errors.New("database unavailable")
	if _, err := service.Detail(context.Background(), "renamed/repo", application.DetailOptions{}); !errors.Is(err, application.ErrReadmeUnavailable) {
		t.Fatal("README failure lost its business category", err)
	}
}

func TestDetailDistinguishesMissingProjectFromOutage(t *testing.T) {
	for _, tc := range []struct{ dependency, want error }{
		{projectsapp.ErrNotFound, application.ErrProjectNotFound},
		{context.DeadlineExceeded, context.DeadlineExceeded},
	} {
		service := application.NewService(&queryStore{}, nil, projectReader{err: tc.dependency}, renderer.RenderHTML)
		if _, err := service.Detail(context.Background(), "owner/repo", application.DetailOptions{}); !errors.Is(err, tc.want) {
			t.Fatal("project failure was misclassified", err)
		}
	}
}
