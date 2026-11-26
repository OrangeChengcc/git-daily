package http

import (
	"encoding/json"
	projectsapp "gitdaily/api/internal/contexts/catalog/projects/application"

	application "gitdaily/api/internal/contexts/content/readme/application"
	"gitdaily/api/internal/testutil"
	"strings"
	"testing"
	"time"
)

func TestReadmeResponseContract(t *testing.T) {
	at := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	html := "<p>README</p>"
	project := projectsapp.Project{ID: "owner/repo", Topics: []string{}}
	projectJSON := json.RawMessage(`{"id":"owner/repo","description":"","language":"","stars":null,"topics":[],"disabled":false,"fork":false,"isTemplate":false,"archived":false,"dataAvailable":false}`)
	result := application.DetailResult{Project: project, Readme: &application.ReadmeDetail{Content: "README", HTML: &html, SourceURL: "https://example.com/README.md", CommitSHA: "commit", ContentHash: "hash", FetchedAt: at}, ReadmeStatus: "ready"}
	testutil.AssertJSON(t, newDetailResponse(result), map[string]any{"project": projectJSON, "readmeStatus": "ready", "readme": map[string]any{"content": "README", "html": html, "sourceUrl": "https://example.com/README.md", "commitSha": "commit", "contentHash": "hash", "fetchedAt": at}})
	result.HTMLOnly = true
	testutil.AssertJSON(t, newDetailResponse(result), map[string]any{"project": projectJSON, "readmeStatus": "ready", "readme": map[string]any{"html": html, "sourceUrl": "https://example.com/README.md", "commitSha": "commit", "contentHash": "hash", "fetchedAt": at}})
	result.HTMLOnly = false
	result.Readme.Content = ""
	encoded, err := json.Marshal(newDetailResponse(result))
	if err != nil || !strings.Contains(string(encoded), `"content":""`) {
		t.Fatal("default mode must preserve empty Markdown field", string(encoded), err)
	}
	result.Readme, result.ReadmeStatus = nil, "missing"
	testutil.AssertJSON(t, newDetailResponse(result), map[string]any{"project": projectJSON, "readme": nil, "readmeStatus": "missing"})
	testutil.AssertJSON(t, newMediaResponse(application.MediaResult{Media: []application.MediaItem{}}), json.RawMessage(`{"media":[]}`))
	testutil.AssertJSON(t, newMediaResponse(application.MediaResult{Media: []application.MediaItem{{Position: 1, Kind: "image", URL: "https://example.com/a.png", Recommended: true}}}), json.RawMessage(`{"media":[{"position":1,"kind":"image","url":"https://example.com/a.png","recommended":true}]}`))
}
