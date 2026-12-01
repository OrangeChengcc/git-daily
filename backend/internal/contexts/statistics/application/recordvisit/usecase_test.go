package recordvisit

import (
	"context"
	"errors"
	"testing"

	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
)

type countingStore struct{ visits int64 }

func (s *countingStore) IncrementVisit(context.Context) error { s.visits++; return nil }

func (s *countingStore) Get(context.Context) (getstatistics.Totals, error) {
	return getstatistics.Totals{TotalVisits: s.visits}, nil
}

type claimingDeduplicator struct{ seen map[string]bool }

func (d *claimingDeduplicator) Acquire(_ context.Context, id string) (VisitClaim, bool, error) {
	if d.seen == nil {
		d.seen = map[string]bool{}
	}
	if d.seen[id] {
		return VisitClaim{}, false, nil
	}
	d.seen[id] = true
	return VisitClaim{Key: id}, true, nil
}

func (*claimingDeduplicator) Release(context.Context, VisitClaim) error { return nil }

type memoryCache struct {
	totals getstatistics.Totals
	set    bool
}

func (c *memoryCache) Get(context.Context) (getstatistics.Totals, bool) { return c.totals, c.set }

func (c *memoryCache) Set(_ context.Context, totals getstatistics.Totals) {
	c.totals, c.set = totals, true
}

type failingReader struct{ err error }

func (r failingReader) Execute(context.Context) (getstatistics.Totals, error) {
	return getstatistics.Totals{}, r.err
}

func (r failingReader) Refresh(context.Context) (getstatistics.Totals, error) {
	return getstatistics.Totals{}, r.err
}

// A committed visit must not be answered from the pre-increment snapshot; the
// fresh totals also replace the cached snapshot for subsequent reads.
func TestAcceptedVisitReturnsFreshTotalsAndRefreshesCache(t *testing.T) {
	store := &countingStore{}
	cache := &memoryCache{set: true}
	reader := getstatistics.New(store, cache)
	service := New(store, &claimingDeduplicator{}, reader)
	const id = "c0a039b0-9454-4572-85c4-927fef5e59f5"
	totals, err := service.Execute(context.Background(), id)
	if err != nil || totals != (getstatistics.Totals{TotalVisits: 1}) {
		t.Fatalf("visit answered from stale cache: %+v %v", totals, err)
	}
	if cached, ok := cache.Get(context.Background()); !ok || cached.TotalVisits != 1 {
		t.Fatalf("cache not refreshed: %+v", cached)
	}
	// A duplicate keeps using the cache even when PostgreSQL cannot be read.
	store.visits = -100
	cache.totals = getstatistics.Totals{TotalVisits: 7}
	totals, err = service.Execute(context.Background(), id)
	if err != nil || totals.TotalVisits != 7 {
		t.Fatalf("duplicate visit bypassed cache: %+v %v", totals, err)
	}
}

func TestFailedFreshReadKeepsClaimAndReturnsError(t *testing.T) {
	store := &countingStore{}
	dedup := &claimingDeduplicator{}
	failure := errors.New("totals unavailable")
	service := New(store, dedup, failingReader{err: failure})
	const id = "c0a039b0-9454-4572-85c4-927fef5e59f5"
	if _, err := service.Execute(context.Background(), id); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if !dedup.seen[id] {
		t.Fatal("ambiguous retry must not count the visit again")
	}
}
