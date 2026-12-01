package http

import (
	"context"
	"errors"
	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"gitdaily/api/internal/contexts/statistics/application/recordvisit"
	"testing"
)

type acceptingDeduplicator struct{}

func (acceptingDeduplicator) Acquire(context.Context, string) (recordvisit.VisitClaim, bool, error) {
	return recordvisit.VisitClaim{}, true, nil
}

func (acceptingDeduplicator) Release(context.Context, recordvisit.VisitClaim) error { return nil }

func testServices(store *FakeStore, deduplicator recordvisit.VisitDeduplicator, cache getstatistics.Cache) (*getstatistics.UseCase, *recordvisit.UseCase) {
	get := getstatistics.New(store, cache)
	return get, recordvisit.New(store, deduplicator, get)
}

func TestRecordVisitRejectsInvalidIDBeforeStorage(t *testing.T) {
	store := &FakeStore{}
	_, service := testServices(store, acceptingDeduplicator{}, nil)
	for _, id := range []string{
		"",
		"c0a039b09454457285c4927fef5e59f5",
		"z0a039b0-9454-4572-85c4-927fef5e59f5",
		"c0a039b0-9454-4572-85c4-927fef5e5--5",
	} {
		if _, err := service.Execute(context.Background(), id); !errors.Is(err, recordvisit.ErrInvalidVisitID) {
			t.Errorf("invalid visit ID %q reached storage: %v", id, err)
		}
	}
	if len(store.Recorded) != 0 {
		t.Fatal("invalid input triggered a visit write")
	}
	// Both cases remain valid; the storage adapter canonicalizes the dedup key.
	for _, id := range []string{
		"c0a039b0-9454-4572-85c4-927fef5e59f5",
		"C0A039B0-9454-4572-85C4-927FEF5E59F5",
	} {
		if _, err := service.Execute(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	if len(store.Recorded) != 2 {
		t.Fatal("valid input was rejected")
	}
}
