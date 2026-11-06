package search

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"gitdaily/api/internal/projects"
)

type keywordStore struct{ Store }

func (keywordStore) Keywords(context.Context, string) ([]KeywordCandidate, error) {
	return []KeywordCandidate{{ProjectID: "owner/first", KeywordScore: 100}, {ProjectID: "owner/second", KeywordScore: 10}}, nil
}
func (keywordStore) CountDocuments(context.Context, string, string) (int64, error) { return 0, nil }

type projectReader struct {
	ids []string
	err error
}

func (r *projectReader) ProjectsByIDs(_ context.Context, ids []string) ([]projects.Project, error) {
	r.ids = append([]string(nil), ids...)
	return []projects.Project{{ID: "owner/second", Description: "second"}, {ID: "owner/first", Description: "first"}}, r.err
}

func TestSearchHydratesBusinessProjectsThroughReader(t *testing.T) {
	reader := &projectReader{}
	service := NewService(keywordStore{}, NewClient("", "", "fixture-model"), nil, reader)
	result, err := service.Search(context.Background(), "fixture")
	if err != nil || len(result.Projects) != 2 {
		t.Fatal(result, err)
	}
	if !reflect.DeepEqual(reader.ids, []string{"owner/first", "owner/second"}) {
		t.Fatal("reader must receive ranked project IDs", reader.ids)
	}
	if result.Projects[0].ID != "owner/first" || result.Projects[1].ID != "owner/second" {
		t.Fatal("hydration must preserve search ranking", result.Projects)
	}
	reader.err = errors.New("project storage unavailable")
	if _, err := service.Search(context.Background(), "fixture"); !errors.Is(err, reader.err) {
		t.Fatal("project-reader failures must propagate", err)
	}
}
