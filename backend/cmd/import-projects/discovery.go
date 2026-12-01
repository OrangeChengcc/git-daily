package main

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"gitdaily/api/internal/adapters/outbound/githubapi"
)

type searchPage func(context.Context, string, int) (githubapi.SearchResult, error)

// Split oversized search ranges before paging: GitHub only exposes the first
// 1000 results of each query. High ranges are completed before lower ranges.
func discoverRepositories(ctx context.Context, query string, limit int, search searchPage) ([]githubapi.Repository, error) {
	root, err := search(ctx, query, 1)
	if err != nil {
		return nil, err
	}
	if root.Incomplete {
		return nil, fmt.Errorf("incomplete discovery response")
	}
	result := make([]githubapi.Repository, 0, limit)
	seen := map[int64]bool{}
	add := func(items []githubapi.Repository) error {
		for _, repo := range items {
			if repo.ID <= 0 || repo.FullName == "" || repo.Stars == nil || *repo.Stars < 0 {
				return fmt.Errorf("invalid discovery candidate")
			}
			if !seen[repo.ID] {
				seen[repo.ID] = true
				result = append(result, repo)
			}
		}
		return nil
	}
	var collect func(string, githubapi.SearchResult) error
	collect = func(q string, first githubapi.SearchResult) error {
		if err := add(first.Items); err != nil {
			return err
		}
		pages := min(10, (first.TotalCount+99)/100)
		for page := 2; page <= pages; page++ {
			response, err := search(ctx, q, page)
			if err != nil {
				return err
			}
			if response.Incomplete {
				return fmt.Errorf("incomplete discovery page")
			}
			if err := add(response.Items); err != nil {
				return err
			}
		}
		slog.Info("repository search range ready", "query", q, "unique_repositories", len(result))
		return nil
	}
	if root.TotalCount <= 1000 || limit <= 1000 {
		if err := collect(query, root); err != nil {
			return nil, err
		}
	} else {
		maxStars := int64(0)
		for _, repo := range root.Items {
			if repo.Stars == nil {
				return nil, fmt.Errorf("missing search stars")
			}
			maxStars = max(maxStars, *repo.Stars)
		}
		var visit func(int64, int64) error
		visit = func(low, high int64) error {
			if len(result) >= limit {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			// Never count the enormous zero-star tail when descending from
			// the top: inspect the upper half first and only descend if needed.
			// This avoids expensive searches over hundreds of millions of repos.
			if low == 0 && high > 0 {
				middle := high / 2
				if err := visit(middle+1, high); err != nil {
					return err
				}
				return visit(0, middle)
			}
			rangeQuery := query + " stars:" + strconv.FormatInt(low, 10) + ".." + strconv.FormatInt(high, 10)
			first, err := search(ctx, rangeQuery, 1)
			if err != nil {
				return err
			}
			if first.Incomplete {
				return fmt.Errorf("incomplete discovery range")
			}
			if first.TotalCount <= 1000 {
				return collect(rangeQuery, first)
			}
			if low == high {
				return fmt.Errorf("more than 1000 repositories tied at %d stars; cannot safely paginate", low)
			}
			middle := low + (high-low)/2
			if err := visit(middle+1, high); err != nil {
				return err
			}
			return visit(low, middle)
		}
		if err := visit(0, maxStars); err != nil {
			return nil, err
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if *result[i].Stars != *result[j].Stars {
			return *result[i].Stars > *result[j].Stars
		}
		return result[i].ID < result[j].ID
	})
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func validateLargeSearchQuery(query string, limit int) error {
	if limit > 1000 {
		for _, token := range strings.Fields(query) {
			if strings.HasPrefix(strings.ToLower(token), "stars:") {
				return fmt.Errorf("for limits over 1000 omit stars qualifiers; discovery adds disjoint ranges automatically")
			}
		}
	}
	return nil
}
