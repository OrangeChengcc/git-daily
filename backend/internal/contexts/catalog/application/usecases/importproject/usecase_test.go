package importproject

import (
	"context"
	"errors"
	"testing"

	"gitdaily/api/internal/contexts/catalog/domain"
	"gitdaily/api/internal/contracts/github"
)

type fakeStore struct {
	id       string
	githubID *int64
	calls    int
}

func (s *fakeStore) Import(_ context.Context, _ github.Repository, resolve func(Existing) (string, error)) (Result, error) {
	s.calls++
	id, err := resolve(Existing{ID: s.id, GitHubID: s.githubID})
	return Result{ID: id, Inserted: s.id == "", Changed: true}, err
}

func TestExecuteValidatesBeforeOpeningAnImport(t *testing.T) {
	store := &fakeStore{}
	useCase := New(store)
	if _, err := useCase.Execute(context.Background(), github.Repository{}); !errors.Is(err, domain.ErrIncompleteMetadata) {
		t.Fatal(err)
	}
	if store.calls != 0 {
		t.Fatal("incomplete metadata reached storage")
	}
}

func TestExecutePreservesExistingIDAndReportsChanges(t *testing.T) {
	stars, forks, subscribers := int64(10), int64(2), int64(1)
	store := &fakeStore{id: "owner/old"}
	result, err := New(store).Execute(context.Background(), github.Repository{
		ID: 42, Name: "current", FullName: "owner/current", Visibility: "private",
		Stars: &stars, Forks: &forks, SubscribersCount: &subscribers,
	})
	if err != nil || result.ID != "owner/old" || result.Inserted || !result.Changed {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
