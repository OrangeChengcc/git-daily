package redis

import (
	"encoding/json"
	"gitdaily/api/internal/adapters/inbound/http/projectview"
	http "gitdaily/api/internal/contexts/catalog/adapters/inbound/http"
	application "gitdaily/api/internal/contexts/catalog/application"
	"gitdaily/api/internal/contexts/catalog/application/queries/listprojects"
	"gitdaily/api/internal/testutil"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestProjectResponseAndLegacyCacheContract(t *testing.T) {
	at := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	ptr := func(value string) *string { return &value }
	zero, id := int64(0), int64(42)
	project := application.Project{
		Owner: &application.Owner{Login: "owner", AvatarURL: "https://avatars.example/1"}, License: ptr("MIT"), GitHubID: &id,
		GitHubName: ptr("repo"), FullName: ptr("owner/repo"), HTMLURL: ptr("https://github.com/owner/repo"),
		SubscribersCount: &zero, Visibility: ptr("public"), IsTemplate: true,
		CloneURL: ptr("https://github.com/owner/repo.git"), SSHURL: ptr("git@github.com:owner/repo.git"),
		ID: "stable/repo", Description: "中文简介", Language: "Go", Stars: &zero, Forks: &zero, GitHubDescription: ptr("original"),
		CreatedAt: &at, UpdatedAt: &at, PushedAt: &at, OpenIssues: &zero, DefaultBranch: "main",
		Topics: []string{"go", "comma,topic", `quote"topic`}, Homepage: ptr("https://example.com"), DataAvailable: true, SyncedAt: &at,
	}
	data, err := os.ReadFile("testdata/project.json")
	if err != nil {
		t.Fatal(err)
	}
	legacy := json.RawMessage(data)
	testutil.AssertJSON(t, projectview.NewProjectResponse(project), legacy)
	testutil.AssertJSON(t, projectToCache(project), legacy)
	var cached projectCacheRecord
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	if got := projectFromCache(cached); !reflect.DeepEqual(got, project) {
		t.Fatal("legacy cache lost business data", got)
	}

	list := listprojects.Result{Projects: []application.Project{project}}
	wantList := map[string]any{"projects": []any{legacy}, "unavailable": false}
	testutil.AssertJSON(t, http.NewListResponse(list), wantList)
	testutil.AssertJSON(t, listToCache(list), wantList)
	if got := listToCache(list).result(); !reflect.DeepEqual(got, list) {
		t.Fatal("list cache round trip", got)
	}

}

func TestProjectResponsesPreserveNullAndEmptyContracts(t *testing.T) {
	testutil.AssertJSON(t, projectview.NewProjectResponse(application.Project{Topics: []string{}}), json.RawMessage(`{"id":"","description":"","language":"","stars":null,"topics":[],"disabled":false,"fork":false,"isTemplate":false,"archived":false,"dataAvailable":false}`))
	testutil.AssertJSON(t, http.NewListResponse(listprojects.Result{Projects: []application.Project{}}), json.RawMessage(`{"projects":[],"unavailable":false}`))
}
