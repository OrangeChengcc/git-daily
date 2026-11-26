package http

import (
	"context"
	"errors"
	application "gitdaily/api/internal/contexts/analytics/statistics/application"
	"testing"
)

type acceptingDeduplicator struct{}

func (acceptingDeduplicator) Acquire(context.Context, string) (application.VisitClaim, bool, error) {
	return application.VisitClaim{}, true, nil
}

func (acceptingDeduplicator) Release(context.Context, application.VisitClaim) error { return nil }

func TestRecordVisitRejectsInvalidIDBeforeStorage(t *testing.T) {
	store := &FakeStore{}
	service := application.NewService(store, acceptingDeduplicator{}, nil)
	for _, id := range []string{
		"",
		"c0a039b09454457285c4927fef5e59f5",
		"z0a039b0-9454-4572-85c4-927fef5e59f5",
		"c0a039b0-9454-4572-85c4-927fef5e5--5",
	} {
		if _, err := service.RecordVisit(context.Background(), id); !errors.Is(err, application.ErrInvalidVisitID) {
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
		if _, err := service.RecordVisit(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	if len(store.Recorded) != 2 {
		t.Fatal("valid input was rejected")
	}
}
