package githubapi

import (
	"context"
	"fmt"
	source "gitdaily/api/internal/shared/github"
	"net/url"
	"strconv"
)

// Search only discovers repositories; full metadata must come from GetRepository.
func (c *Client) SearchRepositories(ctx context.Context, query string, page int) (SearchResult, error) {
	if page < 1 || page > 10 {
		return SearchResult{}, fmt.Errorf("GitHub search page must be between 1 and 10")
	}
	params := url.Values{"q": {query}, "sort": {"stars"}, "order": {"desc"}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}
	var result wireSearchResult
	if err := c.getJSON(ctx, "/search/repositories?"+params.Encode(), &result, 8<<20); err != nil {
		return SearchResult{}, err
	}
	if result.Incomplete {
		return SearchResult{}, fmt.Errorf("GitHub search returned incomplete results")
	}
	for _, repo := range result.Items {
		if repo.ID <= 0 || !source.RepositoryRef(repo.FullName).Valid() {
			return SearchResult{}, fmt.Errorf("invalid repository in GitHub search")
		}
	}
	return result.result(), nil
}
