package renderer

import (
	"strings"
	"testing"
)

const renderSource = "https://github.com/owner/repo/blob/0123456789abcdef0123456789abcdef01234567/docs/README.md"

func TestRenderHTMLSupportsGFMAndCommitPinnedMedia(t *testing.T) {
	content := "# Quick start\n\n[Start](#quick-start)\n\n# Quick start\n\n# 中文标题\n\n" +
		"| Name | Value |\n| --- | --- |\n| A | B |\n\n- [x] Done\n\n~~removed~~\n\n" +
		"```go\nfmt.Println(\"hello\")\n```\n\n" +
		"![Demo](./demo.gif)\n\n[License](../LICENSE)\n\n" +
		`<picture><source srcset="https://cdn.example/a.png 2x"><img src="/assets/demo.png" alt="Demo"></picture>` + "\n\n" +
		`<video src="./demo.mp4" poster="./poster.png"><source src="//cdn.example/demo.webm" type="video/webm"></video>` + "\n\n" +
		`<details><summary>More</summary>Details</details>`
	output, err := RenderHTML(content, renderSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`id="user-content-quick-start"`, `id="user-content-quick-start-1"`, `id="user-content-中文标题"`,
		`href="#user-content-quick-start"`, "<table>", "<del>removed</del>", `type="checkbox"`, `disabled=""`,
		`class="language-go"`, `src="https://raw.githubusercontent.com/owner/repo/0123456789abcdef0123456789abcdef01234567/docs/demo.gif"`,
		`href="https://github.com/owner/repo/blob/0123456789abcdef0123456789abcdef01234567/LICENSE"`,
		`src="https://raw.githubusercontent.com/owner/repo/0123456789abcdef0123456789abcdef01234567/assets/demo.png"`,
		`src="https://raw.githubusercontent.com/owner/repo/0123456789abcdef0123456789abcdef01234567/docs/demo.mp4"`,
		`poster="https://raw.githubusercontent.com/owner/repo/0123456789abcdef0123456789abcdef01234567/docs/poster.png"`,
		`src="https://cdn.example/demo.webm"`, `controls=""`, `preload="none"`,
		`loading="lazy"`, `decoding="async"`, `referrerpolicy="no-referrer"`,
		`target="_blank"`, `rel="noopener noreferrer"`, "<details>", "<summary>More</summary>",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("missing %q in rendered README:\n%s", expected, output)
		}
	}
	if strings.Contains(output, "srcset") {
		t.Fatal("unvalidated srcset must be removed", output)
	}
}

func TestRenderHTMLRemovesActiveHTMLAndUnsafeURLs(t *testing.T) {
	for _, content := range []string{
		`<script>alert(1)</script><iframe src="https://evil.test"></iframe><svg onload="alert(1)"></svg>`,
		`<img src="https://example.com/a.png" onerror="alert(1)" style="position:fixed" srcset="javascript:alert(1)">`,
		`<a href="javascript:alert(1)">bad</a><img src="data:image/svg+xml,bad"><video src="http://example.com/demo.mp4"></video>`,
		`<img src="https://user:secret@example.com/a.png"><a href="file:///etc/passwd">bad</a>`,
		`<a href="jav&#x61;script:alert(1)">bad</a><img src="jav&#x09;ascript:alert(1)">`,
		`<form action="https://evil.test"><input name="project" type="hidden" value="x"><button>Send</button></form>`,
		`<math><mtext><table><mglyph><style><!--</style><img title="--><img src=x onerror=alert(1)>">`,
	} {
		output, err := RenderHTML(content, renderSource)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"<script", "<iframe", "<svg", "<math", "<form", "<button", "onerror=", "onload=", "style=", "srcset=", "javascript:", "data:image", "file:", "user:secret", `src="http:`, `type="hidden"`} {
			if strings.Contains(strings.ToLower(output), forbidden) {
				t.Errorf("unsafe %q survived:\n%s", forbidden, output)
			}
		}
	}
}

func TestRenderHTMLVersionIncludesSourceCommitAndAcceptsEmptyOutput(t *testing.T) {
	first, err := RenderHTML("![Demo](demo.png)", renderSource)
	if err != nil {
		t.Fatal(err)
	}
	second, err := RenderHTML("![Demo](demo.png)", strings.Replace(renderSource, "0123456789abcdef0123456789abcdef01234567", strings.Repeat("b", 40), 1))
	if err != nil || first == second || !strings.Contains(second, strings.Repeat("b", 40)+"/docs/demo.png") {
		t.Fatal("unchanged README must resolve media using the current commit", second, err)
	}
	for _, content := range []string{"", "<script>alert(1)</script>"} {
		if output, err := RenderHTML(content, renderSource); err != nil || output != "" {
			t.Fatalf("empty/sanitized-away content is a valid render: %q, %v", output, err)
		}
	}
	for _, source := range []string{"", "https://evil.test/owner/repo/blob/main/README.md", "https://user:pass@github.com/owner/repo/blob/main/README.md", "https://github.com/owner/repo"} {
		if _, err := RenderHTML("# README", source); err == nil {
			t.Errorf("accepted invalid source %q", source)
		}
	}
}
