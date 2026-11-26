package renderer

import (
	"testing"
)

func TestExtractMediaResolvesMarkdownAndHTML(t *testing.T) {
	content := `![demo](docs/demo.gif "Demo")
<picture><source srcset="https://cdn.example.com/dark.svg 2x, https://cdn.example.com/light.svg"></picture>
<img src="assets/screenshot.png" alt="Screenshot">`
	media := ExtractMedia(content, "owner/repo", "abc123", "README.md")
	if len(media) != 4 {
		t.Fatalf("expected four media links, got %d", len(media))
	}
	if media[0].URL != "https://raw.githubusercontent.com/owner/repo/abc123/docs/demo.gif" || media[0].Kind != "animation" {
		t.Fatalf("markdown media was not resolved: %+v", media[0])
	}
	if media[3].URL != "https://raw.githubusercontent.com/owner/repo/abc123/assets/screenshot.png" {
		t.Fatalf("relative HTML media was not resolved: %+v", media[3])
	}
}

func TestExtractMediaSkipsUnsafeURLs(t *testing.T) {
	media := ExtractMedia(`![x](javascript:alert(1)) ![y](data:image/png;base64,abc)`, "owner/repo", "abc123", "README.md")
	if len(media) != 0 {
		t.Fatalf("unsafe media URL should be skipped: %+v", media)
	}
}

func TestRepositoryRootMedia(t *testing.T) {
	items := ExtractMedia("![root](/assets/demo.gif)", "owner/repo", "commit", "docs/README.md")
	if len(items) != 1 || items[0].URL != "https://raw.githubusercontent.com/owner/repo/commit/assets/demo.gif" {
		t.Fatalf("root-relative link escaped repository: %#v", items)
	}
}
