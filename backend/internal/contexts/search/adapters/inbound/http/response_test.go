package http

import (
	"encoding/json"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	"gitdaily/api/internal/contexts/search/application/searchprojects"
	"gitdaily/api/internal/testutil"
	"testing"
)

func TestSearchResponseContract(t *testing.T) {
	project := catalogapi.Project{ID: "owner/repo", Topics: []string{}}
	result := searchprojects.SearchResult{Query: "go", Projects: []searchprojects.Hit{{Project: project, Score: 1.5, MatchType: "hybrid"}}, Mode: "hybrid", IndexedProjects: 1}
	testutil.AssertJSON(t, newSearchResponse(result), json.RawMessage(`{"query":"go","projects":[{"id":"owner/repo","description":"","language":"","stars":null,"topics":[],"disabled":false,"fork":false,"isTemplate":false,"archived":false,"dataAvailable":false,"score":1.5,"matchType":"hybrid"}],"mode":"hybrid","degraded":false,"indexedProjects":1}`))
	result.Projects = []searchprojects.Hit{}
	testutil.AssertJSON(t, newSearchResponse(result), json.RawMessage(`{"query":"go","projects":[],"mode":"hybrid","degraded":false,"indexedProjects":1}`))
}
