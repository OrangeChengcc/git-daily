package renderer

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Bump this when Markdown, sanitization or URL/anchor rules change. Old renders
// are never served by a new renderer version and are rebuilt from saved text.
const RendererVersion = "readme-html-v3-security"

type Renderer struct{}

func New() Renderer { return Renderer{} }

func (Renderer) Render(content, sourceURL string) (string, error) {
	return RenderHTML(content, sourceURL)
}
func (Renderer) Version() string { return RendererVersion }

func RenderHTML(content, sourceURL string) (string, error) {
	source, err := url.Parse(sourceURL)
	if err != nil || source.Scheme != "https" || source.Host != "github.com" || source.User != nil {
		return "", fmt.Errorf("invalid README source URL")
	}
	parts := strings.SplitN(strings.TrimPrefix(source.Path, "/"), "/", 5)
	if len(parts) != 5 || parts[0] == "" || parts[1] == "" || parts[2] != "blob" || parts[3] == "" || parts[4] == "" {
		return "", fmt.Errorf("invalid README source path")
	}
	var raw bytes.Buffer
	markdown := goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(goldhtml.WithUnsafe()))
	if err := markdown.Convert([]byte(content), &raw); err != nil {
		return "", err
	}
	// Raw HTML is permitted by the Markdown parser only so the allowlist below
	// can retain common README markup. Never publish the unsanitized output.
	policy := bluemonday.UGCPolicy()
	policy.AllowElements("picture", "video", "source", "details", "summary")
	policy.AllowAttrs("src", "poster").OnElements("video")
	policy.AllowAttrs("src", "type").OnElements("source")
	policy.AllowAttrs("open").OnElements("details")
	policy.AllowAttrs("align").Matching(regexp.MustCompile(`^(left|center|right)$`)).OnElements("th", "td")
	policy.AllowAttrs("class").Matching(regexp.MustCompile(`^language-[a-zA-Z0-9_+-]+$`)).OnElements("code")
	policy.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	policy.AllowAttrs("checked", "disabled").OnElements("input")
	nodes, err := html.ParseFragment(strings.NewReader(policy.Sanitize(raw.String())), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, node := range nodes {
		root.AppendChild(node)
	}
	skippedLevel := 0
	filterSections(root, &skippedLevel)
	filterMedia(root)
	ids := map[string]bool{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			attrs := node.Attr[:0]
			for _, attr := range node.Attr {
				switch attr.Key {
				case "href", "src", "poster":
					attr.Val = resolveReadmeURL(attr.Val, parts, attr.Key != "href")
					if attr.Val == "" {
						continue
					}
				case "id", "name":
					// Prefix user-controlled identifiers to avoid DOM clobbering.
					attr.Val = "user-content-" + strings.TrimPrefix(attr.Val, "user-content-")
				}
				attrs = append(attrs, attr)
			}
			node.Attr = attrs
			if len(node.Data) == 2 && node.Data[0] == 'h' && node.Data[1] >= '1' && node.Data[1] <= '6' && attribute(node, "id") == "" {
				setAttribute(node, "id", "user-content-"+headingSlug(nodeText(node)))
			}
			if id := attribute(node, "id"); id != "" {
				unique := id
				for suffix := 1; ids[unique]; suffix++ {
					unique = fmt.Sprintf("%s-%d", id, suffix)
				}
				ids[unique] = true
				setAttribute(node, "id", unique)
			}
			switch node.Data {
			case "a":
				if href := attribute(node, "href"); href != "" && !strings.HasPrefix(href, "#") {
					setAttribute(node, "target", "_blank")
					setAttribute(node, "rel", "noopener noreferrer")
				}
			case "img":
				setAttribute(node, "loading", "lazy")
				setAttribute(node, "decoding", "async")
				setAttribute(node, "referrerpolicy", "no-referrer")
			case "video":
				setAttribute(node, "controls", "")
				setAttribute(node, "preload", "none")
			case "input":
				// GFM task lists are display-only; never emit interactive forms.
				setAttribute(node, "type", "checkbox")
				setAttribute(node, "disabled", "")
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	var output bytes.Buffer
	for node := root.FirstChild; node != nil; node = node.NextSibling {
		walk(node)
		if err := html.Render(&output, node); err != nil {
			return "", err
		}
	}
	return output.String(), nil
}

func resolveReadmeURL(value string, source []string, media bool) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "#") {
		if media {
			return ""
		}
		return "#user-content-" + strings.TrimPrefix(value[1:], "user-content-")
	}
	host := "github.com"
	rootPath := "/" + source[0] + "/" + source[1] + "/blob/" + source[3] + "/"
	if media {
		host = "raw.githubusercontent.com"
		rootPath = "/" + source[0] + "/" + source[1] + "/" + source[3] + "/"
	}
	base := &url.URL{Scheme: "https", Host: host, Path: rootPath + source[4]}
	ref, err := url.Parse(value)
	if err != nil {
		return ""
	}
	if ref.Host == "" && ref.Scheme == "" && strings.HasPrefix(ref.Path, "/") {
		ref.Path = rootPath + strings.TrimPrefix(ref.Path, "/")
		ref.RawPath = ""
	}
	resolved := base.ResolveReference(ref)
	if resolved.User != nil || (resolved.Scheme != "https" && (media || (resolved.Scheme != "http" && resolved.Scheme != "mailto"))) {
		return ""
	}
	return resolved.String()
}

func attribute(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func setAttribute(node *html.Node, key, value string) {
	for index := range node.Attr {
		if node.Attr[index].Key == key {
			node.Attr[index].Val = value
			return
		}
	}
	node.Attr = append(node.Attr, html.Attribute{Key: key, Val: value})
}

func nodeText(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	var text strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text.WriteString(nodeText(child))
	}
	return text.String()
}

func headingSlug(value string) string {
	var slug strings.Builder
	for _, char := range strings.ToLower(value) {
		switch {
		case unicode.IsSpace(char):
			slug.WriteByte('-')
		case char == '-' || char == '_' || unicode.IsLetter(char) || unicode.IsNumber(char) || unicode.IsMark(char):
			slug.WriteRune(char)
		}
	}
	return slug.String()
}
