package postgres

import (
	"testing"

	"gitdaily/api/internal/adapters/outbound/github"
)

func TestStarredRepositoryWithoutSubscriberCount(t *testing.T) {
	// GitHub's starred list omits subscribers_count, unlike GET /repos/{owner}/{repo}.
	var repo github.Repository
	if err := github.DecodeCheckpoint([]byte(`{"id":42,"name":"repo","full_name":"owner/repo","stargazers_count":12,"forks_count":0}`), &repo); err != nil {
		t.Fatal(err)
	}
	params := githubMetadataParams("owner/repo", repo)
	if !params.Stars.Valid || params.Stars.Int64 != 12 || !params.Forks.Valid || params.Forks.Int64 != 0 {
		t.Fatal("star and fork counts must preserve real zero values")
	}
	if params.SubscribersCount.Valid {
		t.Fatal("missing subscriber count must remain unknown")
	}
}
