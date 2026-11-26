package renderer

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Derive the public media list from the same filtered HTML as the detail page.
// Original Markdown remains intact and is never used to re-add removed avatars.
func MediaFromHTML(rendered string) []Media {
	root, err := html.Parse(strings.NewReader(rendered))
	if err != nil {
		return []Media{}
	}
	result := []Media{}
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && (node.Data == "img" || node.Data == "video" || node.Data == "source") {
			value := attribute(node, "src")
			parsed, err := url.Parse(value)
			if err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && !seen[value] {
				seen[value] = true
				kind := mediaKind(parsed.Path)
				if node.Data == "video" || (node.Data == "source" && node.Parent != nil && node.Parent.Data == "video") {
					kind = "video"
				}
				result = append(result, Media{Kind: kind, URL: value, AltText: attribute(node, "alt"), Title: attribute(node, "title"), Recommended: len(result) < 3})
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return result
}

type Media struct {
	Kind        string
	URL         string
	AltText     string
	Title       string
	Recommended bool
}

var (
	markdownImage = regexp.MustCompile(`!\[([^\]]*)\]\(\s*<?([^\s>]+)>?(?:\s+["']([^"']*)["'])?\s*\)`)
	htmlImage     = regexp.MustCompile(`(?is)<(?:img|source)\b[^>]*\b(?:src|srcset)\s*=\s*["']([^"']+)["'][^>]*>`)
	htmlAlt       = regexp.MustCompile(`(?is)\balt\s*=\s*["']([^"']*)["']`)
)

func ExtractMedia(content, repository, commitSHA, readmePath string) []Media {
	base := "https://raw.githubusercontent.com/" + repository + "/" + commitSHA + "/" + readmePath
	seen := make(map[string]bool)
	result := make([]Media, 0)
	add := func(raw, alt, title string, srcset bool) {
		candidates := []string{raw}
		if srcset {
			candidates = strings.Split(raw, ",")
		}
		for _, candidate := range candidates {
			fields := strings.Fields(candidate)
			if len(fields) == 0 {
				continue
			}
			value := strings.TrimSpace(fields[0])
			resolved, ok := resolveMediaURL(base, value)
			if !ok || seen[resolved] {
				continue
			}
			seen[resolved] = true
			result = append(result, Media{Kind: mediaKind(resolved), URL: resolved, AltText: strings.TrimSpace(alt), Title: strings.TrimSpace(title), Recommended: len(result) < 3})
		}
	}
	for _, match := range markdownImage.FindAllStringSubmatch(content, -1) {
		add(match[2], match[1], match[3], false)
	}
	for _, match := range htmlImage.FindAllStringSubmatch(content, -1) {
		alt := ""
		if altMatch := htmlAlt.FindStringSubmatch(match[0]); len(altMatch) > 1 {
			alt = altMatch[1]
		}
		add(match[1], alt, "", strings.Contains(strings.ToLower(match[0]), "srcset"))
	}
	return result
}

func resolveMediaURL(base, value string) (string, bool) {
	value = strings.TrimSpace(strings.Trim(value, "<>"))
	if value == "" || strings.HasPrefix(value, "#") || strings.HasPrefix(strings.ToLower(value), "data:") {
		return "", false
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return "", false
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", false
	}
	// A leading slash is relative to the repository root, not the CDN host.
	if parsed.Host == "" && parsed.Scheme == "" && strings.HasPrefix(parsed.Path, "/") {
		parts := strings.SplitN(strings.TrimPrefix(baseURL.Path, "/"), "/", 4)
		if len(parts) < 4 {
			return "", false
		}
		parsed.Path = "/" + strings.Join(parts[:3], "/") + parsed.Path
	}
	resolved := baseURL.ResolveReference(parsed)
	if resolved.Scheme != "https" {
		return "", false
	}
	resolved.Fragment = ""
	return resolved.String(), true
}

func mediaKind(value string) string {
	ext := strings.ToLower(path.Ext(value))
	switch ext {
	case ".gif", ".apng":
		return "animation"
	case ".mp4", ".webm", ".mov", ".m4v":
		return "video"
	default:
		return "image"
	}
}
