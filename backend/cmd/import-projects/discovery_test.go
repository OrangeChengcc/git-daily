package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"gitdaily/api/internal/adapters/outbound/githubapi"
)

func TestDiscoveryPartitionsBeyondSearchLimit(t *testing.T) {
	all := make([]githubapi.Repository, 3500)
	for i := range all {
		stars := int64(200000 - i/2)
		all[i] = githubapi.Repository{ID: int64(i + 1), FullName: fmt.Sprintf("owner/repo-%d", i+1), Stars: &stars}
	}
	// Splitting must preserve the correct selection across equal-star boundaries.
	calls := 0
	search := func(_ context.Context, q string, page int) (githubapi.SearchResult, error) {
		calls++
		if strings.Contains(q, " stars:0..") {
			t.Fatal("must not query the zero-star tail", q)
		}
		low, high := int64(0), int64(1000000)
		if _, suffix, ok := strings.Cut(q, " stars:"); ok {
			if _, err := fmt.Sscanf(suffix, "%d..%d", &low, &high); err != nil {
				t.Fatal(err)
			}
		}
		var matches []githubapi.Repository
		for _, repo := range all {
			if *repo.Stars >= low && *repo.Stars <= high {
				matches = append(matches, repo)
			}
		}
		if len(matches) > 1000 && page != 1 {
			t.Fatal("attempted to page an oversized query", q, page)
		}
		start := min((page-1)*100, len(matches))
		end := min(start+100, len(matches))
		return githubapi.SearchResult{TotalCount: len(matches), Items: matches[start:end]}, nil
	}
	selected, err := discoverRepositories(context.Background(), "is:public fork:true", 3000, search)
	if err != nil || len(selected) != 3000 {
		t.Fatal(len(selected), err)
	}
	for i, repo := range selected {
		if repo.ID != int64(i+1) {
			t.Fatal("ranking/identity lost at boundary", i, repo.ID)
		}
	}
	if calls < 30 {
		t.Fatal("unexpected discovery", calls)
	}
}

func TestDiscoveryDeduplicatesAndSortsTies(t *testing.T) {
	star := int64(100)
	selected, err := discoverRepositories(context.Background(), "is:public", 100, func(context.Context, string, int) (githubapi.SearchResult, error) {
		return githubapi.SearchResult{TotalCount: 3, Items: []githubapi.Repository{{ID: 2, FullName: "o/two", Stars: &star}, {ID: 1, FullName: "o/one", Stars: &star}, {ID: 2, FullName: "o/two", Stars: &star}}}, nil
	})
	if err != nil || len(selected) != 2 || selected[0].ID != 1 || selected[1].ID != 2 {
		t.Fatal(selected, err)
	}
}

func TestDiscoveryRejectsUnpageableTie(t *testing.T) {
	zero := int64(0)
	_, err := discoverRepositories(context.Background(), "is:public", 3000, func(context.Context, string, int) (githubapi.SearchResult, error) {
		return githubapi.SearchResult{TotalCount: 1500, Items: []githubapi.Repository{{ID: 1, FullName: "o/r", Stars: &zero}}}, nil
	})
	if err == nil {
		t.Fatal("must not silently truncate a star bucket")
	}
}

func TestDiscoveryCancelledAndIncomplete(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := discoverRepositories(ctx, "is:public", 3000, func(ctx context.Context, _ string, _ int) (githubapi.SearchResult, error) {
		return githubapi.SearchResult{}, ctx.Err()
	})
	if err == nil {
		t.Fatal("cancellation ignored")
	}
	_, err = discoverRepositories(context.Background(), "is:public", 3000, func(context.Context, string, int) (githubapi.SearchResult, error) {
		return githubapi.SearchResult{Incomplete: true}, nil
	})
	if err == nil {
		t.Fatal("incomplete discovery accepted")
	}
	for _, tc := range []struct {
		q     string
		limit int
		valid bool
	}{{"is:public", 3000, true}, {"stars:>=10000", 1000, true}, {"stars:>=10000", 3000, false}} {
		if err := validateLargeSearchQuery(tc.q, tc.limit); (err == nil) != tc.valid {
			t.Fatal(tc, err)
		}
	}
}
