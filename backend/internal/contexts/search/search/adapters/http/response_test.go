package http

import (
	"encoding/json"
	projectsapp "gitdaily/api/internal/contexts/catalog/projects/application"

	application "gitdaily/api/internal/contexts/search/search/application"
	"gitdaily/api/internal/testutil"
	"testing"
)

func TestSearchResponseContract(t *testing.T) {
	project := projectsapp.Project{ID: "owner/repo", Topics: []string{}}
	result := application.SearchResult{Query: "go", Projects: []application.Hit{{Project: project, Score: 1.5, MatchType: "hybrid"}}, Mode: "hybrid", IndexedProjects: 1}
	testutil.AssertJSON(t, newSearchResponse(result), json.RawMessage(`{"query":"go","projects":[{"id":"owner/repo","description":"","language":"","stars":null,"topics":[],"disabled":false,"fork":false,"isTemplate":false,"archived":false,"dataAvailable":false,"score":1.5,"matchType":"hybrid"}],"mode":"hybrid","degraded":false,"indexedProjects":1}`))
	result.Projects = []application.Hit{}
	testutil.AssertJSON(t, newSearchResponse(result), json.RawMessage(`{"query":"go","projects":[],"mode":"hybrid","degraded":false,"indexedProjects":1}`))
	testutil.AssertJSON(t, newInspirationsResponse(application.InspirationsResult{Items: []application.Inspiration{{ID: 1, Label: "工具", Query: "go", Lane: 0, Position: 0, Highlighted: false}}}), json.RawMessage(`{"items":[{"id":1,"label":"工具","query":"go","lane":0,"position":0,"highlighted":false}]}`))
}
