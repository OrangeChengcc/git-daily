package postgres

import (
	"testing"

	"gitdaily/api/internal/adapters/outbound/githubapi"
)

func TestStarredRepositoryWithoutSubscriberCount(t *testing.T) {
	// GitHub's starred list omits subscribers_count, unlike GET /repos/{owner}/{repo}.
	var repo githubapi.Repository
	if err := githubapi.DecodeCheckpoint([]byte(`{"id":42,"name":"repo","full_name":"owner/repo","stargazers_count":12,"forks_count":0}`), &repo); err != nil {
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

func TestGithubMetadataParamsPreservesUnknownVisibility(t *testing.T) {
	repo := githubapi.Repository{Visibility: ""}
	if params := githubMetadataParams("owner/repo", repo); params.Visibility.Valid {
		t.Fatal("unknown visibility must be written as NULL so stored access is preserved")
	}
	repo.Visibility = "public"
	if params := githubMetadataParams("owner/repo", repo); !params.Visibility.Valid || params.Visibility.String != "public" {
		t.Fatalf("valid visibility must be written: %+v", params.Visibility)
	}
}
