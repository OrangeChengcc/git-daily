package searchprojects

import (
	"testing"

	"gitdaily/api/internal/contexts/search/application/indexing"
)

func testVector(axis int) []float32 { v := make([]float32, indexing.Dimensions); v[axis] = 1; return v }

func TestFusionPreservesExactNamesAndCombinesSignals(t *testing.T) {
	ks := []KeywordCandidate{{ProjectID: "exact/repo", KeywordScore: 100}, {ProjectID: "both/repo", KeywordScore: 10}, {ProjectID: "keyword/repo", KeywordScore: 1}}
	vs := []VectorCandidate{{ProjectID: "semantic/repo", Similarity: .9}, {ProjectID: "both/repo", Similarity: .8}, {ProjectID: "exact/repo", Similarity: .6}}
	got := fuse(ks, vs)
	if len(got) != 4 || got[0].id != "exact/repo" || got[1].id != "both/repo" {
		t.Fatal("exact or combined relevance was lost", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].score > got[i-1].score {
			t.Fatal("unstable ordering")
		}
	}
}
