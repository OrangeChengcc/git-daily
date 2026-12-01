package readme

import (
	"context"
	"errors"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	"gitdaily/api/internal/contexts/readme/application/getreadme"
	"testing"
)

type queryStore struct {
	getreadme.Store
	readID  string
	options getreadme.DetailOptions
	err     error
}

func (s *queryStore) ReadDetail(_ context.Context, id string, options getreadme.DetailOptions) (*getreadme.ReadmeDetail, string, error) {
	s.readID = id
	s.options = options
	return &getreadme.ReadmeDetail{Content: "saved README"}, "ready", s.err
}

type projectReader struct{ err error }

func (r projectReader) GetProject(context.Context, string) (catalogapi.Project, error) {
	return catalogapi.Project{ID: "stable/repo"}, r.err
}

func TestDetailResolvesCurrentPathToStableProject(t *testing.T) {
	store := &queryStore{}
	service := getreadme.New(store, projectReader{})
	result, err := service.Detail(context.Background(), "renamed/repo", getreadme.DetailOptions{})
	if err != nil || store.readID != "stable/repo" || result.Project.ID != "stable/repo" || result.ReadmeStatus != "ready" || result.Readme == nil {
		t.Fatal("README must be read by stable project ID", result, err)
	}
	store.err = errors.New("database unavailable")
	if _, err := service.Detail(context.Background(), "renamed/repo", getreadme.DetailOptions{}); !errors.Is(err, getreadme.ErrReadmeUnavailable) {
		t.Fatal("README failure lost its business category", err)
	}
}

func TestDetailDistinguishesMissingProjectFromOutage(t *testing.T) {
	for _, tc := range []struct{ dependency, want error }{
		{catalogapi.ErrNotFound, getreadme.ErrProjectNotFound},
		{context.DeadlineExceeded, context.DeadlineExceeded},
	} {
		service := getreadme.New(&queryStore{}, projectReader{err: tc.dependency})
		if _, err := service.Detail(context.Background(), "owner/repo", getreadme.DetailOptions{}); !errors.Is(err, tc.want) {
			t.Fatal("project failure was misclassified", err)
		}
	}
}
