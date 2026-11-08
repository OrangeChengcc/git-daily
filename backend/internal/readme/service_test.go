package readme

import (
	"context"
	"errors"
	"testing"

	"gitdaily/api/internal/projects"
)

type queryStore struct {
	Store
	readID  string
	options DetailOptions
	err     error
}

func (s *queryStore) ReadDetail(_ context.Context, id string, options DetailOptions) (*ReadmeDetail, string, error) {
	s.readID = id
	s.options = options
	return &ReadmeDetail{Content: "saved README"}, "ready", s.err
}

type projectReader struct{ err error }

func (r projectReader) GetProject(context.Context, string) (projects.Project, error) {
	return projects.Project{ID: "stable/repo"}, r.err
}

func TestDetailResolvesCurrentPathToStableProject(t *testing.T) {
	store := &queryStore{}
	service := NewService(store, nil, projectReader{})
	result, err := service.Detail(context.Background(), "renamed/repo", DetailOptions{})
	if err != nil || store.readID != "stable/repo" || result.Project.ID != "stable/repo" || result.ReadmeStatus != "ready" || result.Readme == nil {
		t.Fatal("README must be read by stable project ID", result, err)
	}
	store.err = errors.New("database unavailable")
	if _, err := service.Detail(context.Background(), "renamed/repo", DetailOptions{}); !errors.Is(err, ErrReadmeUnavailable) {
		t.Fatal("README failure lost its business category", err)
	}
}

func TestDetailDistinguishesMissingProjectFromOutage(t *testing.T) {
	for _, tc := range []struct{ dependency, want error }{
		{projects.ErrNotFound, ErrProjectNotFound},
		{context.DeadlineExceeded, context.DeadlineExceeded},
	} {
		service := NewService(&queryStore{}, nil, projectReader{err: tc.dependency})
		if _, err := service.Detail(context.Background(), "owner/repo", DetailOptions{}); !errors.Is(err, tc.want) {
			t.Fatal("project failure was misclassified", err)
		}
	}
}
