package renderer

import (
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Match explicit editorial sections, never a substring such as "support" in
// "Platform support" or "Contributing" in a technical contribution guide.
func promotionalHeading(value string) bool {
	var label strings.Builder
	for _, char := range strings.ToLower(value) {
		if unicode.IsLetter(char) || unicode.IsNumber(char) || unicode.IsSpace(char) {
			label.WriteRune(char)
		}
	}
	text := strings.Join(strings.Fields(label.String()), " ")
	for _, phrase := range []string{
		"sponsor", "sponsors", "sponsorship", "sponsorships", "our sponsors", "special sponsor", "special sponsors",
		"backers", "our backers", "supporters", "our supporters", "financial contributors", "sponsors and backers",
		"sponsors and supporters", "sponsors supporters", "support us", "support this project", "support the project",
		"donate", "donations", "donation", "funding", "contributors", "our contributors", "all contributors",
		"赞助", "赞助商", "赞助者", "赞助支持", "赞助我们", "特别赞助", "捐赠", "捐赠支持", "支持我们", "贡献者", "贡献者列表",
	} {
		if text == phrase {
			return true
		}
	}
	for _, tier := range []string{"platinum", "gold", "silver", "bronze", "diamond", "enterprise"} {
		if text == tier+" sponsors" || text == tier+" sponsor" {
			return true
		}
	}
	return false
}

func headingLevel(node *html.Node) int {
	if node.Type == html.ElementNode && len(node.Data) == 2 && node.Data[0] == 'h' && node.Data[1] >= '1' && node.Data[1] <= '6' {
		return int(node.Data[1] - '0')
	}
	return 0
}

// Walk in document order with a shared section depth so HTML wrappers do not
// let a removed heading swallow a later peer section in a different wrapper.
func filterSections(parent *html.Node, skippedLevel *int) {
	for node := parent.FirstChild; node != nil; {
		next := node.NextSibling
		if level := headingLevel(node); level > 0 {
			if *skippedLevel > 0 && level <= *skippedLevel {
				*skippedLevel = 0
			}
			if *skippedLevel == 0 && promotionalHeading(nodeText(node)) {
				*skippedLevel = level
			}
			if *skippedLevel > 0 {
				parent.RemoveChild(node)
				node = next
				continue
			}
		}
		wasSkipping := *skippedLevel > 0
		if node.FirstChild != nil {
			filterSections(node, skippedLevel)
			if node.FirstChild == nil && (wasSkipping || *skippedLevel > 0) {
				parent.RemoveChild(node)
			}
		} else if *skippedLevel > 0 {
			parent.RemoveChild(node)
		}
		node = next
	}
}

func promotionalMedia(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	host, path := strings.ToLower(parsed.Hostname()), strings.ToLower(parsed.Path)
	switch host {
	case "contrib.rocks":
		return path == "/image"
	case "opencollective.com", "www.opencollective.com":
		return strings.Contains(path, "/contributors") || strings.Contains(path, "/sponsors") || strings.Contains(path, "/backers")
	case "avatars.githubusercontent.com", "avatars0.githubusercontent.com", "avatars1.githubusercontent.com":
		return false // Single author avatars and project logos are valid content.
	}
	return false
}

func sponsorLink(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	host, path := strings.ToLower(parsed.Hostname()), strings.ToLower(parsed.Path)
	return host == "opencollective.com" || host == "www.opencollective.com" ||
		((host == "github.com" || host == "www.github.com") && strings.HasPrefix(path, "/sponsors/")) ||
		host == "patreon.com" || host == "www.patreon.com" || host == "buymeacoffee.com" || host == "ko-fi.com"
}

func avatarImage(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return (strings.HasPrefix(host, "avatars") && strings.HasSuffix(host, ".githubusercontent.com")) || host == "www.gravatar.com" || host == "gravatar.com"
}

func containsImage(node *html.Node) bool {
	if node.Type == html.ElementNode && node.Data == "img" {
		return true
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if containsImage(child) {
			return true
		}
	}
	return false
}

func avatarWall(node *html.Node) bool {
	if node.Type != html.ElementNode || (node.Data != "p" && node.Data != "div" && node.Data != "table") {
		return false
	}
	avatars, otherImages, hasContent := 0, 0, false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if headingLevel(n) > 0 || (n.Type == html.ElementNode && (n.Data == "pre" || n.Data == "video")) {
			hasContent = true
		}
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) != "" {
			// Real explanations and attribution text are retained.
			hasContent = true
		}
		if n.Type == html.ElementNode && n.Data == "img" {
			if avatarImage(attribute(n, "src")) {
				avatars++
			} else {
				otherImages++
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return avatars >= 3 && otherImages == 0 && !hasContent
}

func filterMedia(parent *html.Node) {
	for node := parent.FirstChild; node != nil; {
		next := node.NextSibling
		remove := avatarWall(node) || (node.Type == html.ElementNode && node.Data == "img" && promotionalMedia(attribute(node, "src"))) ||
			(node.Type == html.ElementNode && node.Data == "a" && sponsorLink(attribute(node, "href")) && containsImage(node) && strings.TrimSpace(nodeText(node)) == "")
		if remove {
			parent.RemoveChild(node)
		} else {
			filterMedia(node)
			// Drop empty links/wrappers left by removing an image wall.
			if node.Type == html.ElementNode && node.FirstChild == nil && (node.Data == "a" || node.Data == "picture") {
				parent.RemoveChild(node)
			}
		}
		node = next
	}
}
