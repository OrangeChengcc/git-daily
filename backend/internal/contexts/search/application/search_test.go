package application

import (
	"strings"
	"testing"
)

func testVector(axis int) []float32 { v := make([]float32, Dimensions); v[axis] = 1; return v }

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

func TestDocumentTracksContentButNotPopularity(t *testing.T) {
	src := Source{FullName: "browser/test", GithubDescription: "Browser automation", Readme: "# Browser\n[Tasks](https://example.com)\n```sh\ninstall something\n```"}
	text, hash := Document(src)
	if strings.Contains(text, "https://") || strings.Contains(text, "install something") {
		t.Fatal("README noise retained", text)
	}
	src.GithubDescription = "Browser automation with Python"
	_, next := Document(src)
	if hash == next {
		t.Fatal("source change did not update hash")
	}
}
