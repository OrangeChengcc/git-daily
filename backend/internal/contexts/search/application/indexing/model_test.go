package indexing

import (
	"strings"
	"testing"
)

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
