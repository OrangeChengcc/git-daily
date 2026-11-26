package github

import (
	"context"
	"fmt"
	source "gitdaily/api/internal/contracts/github"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type TrendingEntry = source.TrendingEntry

type TrendingClient struct {
	baseURL string
	http    *http.Client
}

func NewTrendingClient(baseURL, proxyURL string) (*TrendingClient, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL != "" {
		proxy, err := url.Parse(proxyURL)
		if err != nil || proxy.Host == "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
			return nil, fmt.Errorf("invalid GitHub Trending proxy")
		}
		transport.Proxy = http.ProxyURL(proxy)
	}
	return &TrendingClient{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func TrendingURL(period string) string { return "https://github.com/trending?since=" + period }

func (c *TrendingClient) GetTrending(ctx context.Context, period string) ([]TrendingEntry, error) {
	if period != "daily" && period != "weekly" && period != "monthly" {
		return nil, fmt.Errorf("invalid trending period")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/trending?since="+period, nil)
	if err != nil {
		return nil, fmt.Errorf("create GitHub Trending request")
	}
	request.Header.Set("Accept", "text/html")
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	request.Header.Set("User-Agent", "GitDaily")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("GitHub Trending request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub Trending returned HTTP %d", response.StatusCode)
	}
	return parseTrending(io.LimitReader(response.Body, 4<<20), period)
}

var trendingGrowth = regexp.MustCompile(`([0-9][0-9,]*) stars? (today|this week|this month)`)

func parseTrending(reader io.Reader, period string) ([]TrendingEntry, error) {
	root, err := html.Parse(reader)
	if err != nil {
		return nil, fmt.Errorf("invalid GitHub Trending HTML")
	}
	var entries []TrendingEntry
	seen := map[string]bool{}
	var walk func(*html.Node) error
	walk = func(node *html.Node) error {
		if len(entries) == 15 {
			return nil
		}
		if node.Type == html.ElementNode && node.Data == "article" && hasClass(node, "Box-row") {
			var repository string
			var findHeading func(*html.Node)
			findHeading = func(n *html.Node) {
				if repository != "" {
					return
				}
				if n.Type == html.ElementNode && n.Data == "h2" {
					for child := n.FirstChild; child != nil; child = child.NextSibling {
						if child.Type == html.ElementNode && child.Data == "a" {
							path := strings.TrimPrefix(attribute(child, "href"), "/")
							if repositoryID.MatchString(path) {
								repository = path
								return
							}
						}
					}
				}
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					findHeading(child)
				}
			}
			findHeading(node)
			var growthText string
			var findGrowth func(*html.Node)
			findGrowth = func(n *html.Node) {
				if n.Type == html.ElementNode && n.Data == "span" && hasClass(n, "float-sm-right") {
					growthText = nodeText(n)
					return
				}
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					findGrowth(child)
				}
			}
			findGrowth(node)
			match := trendingGrowth.FindStringSubmatch(strings.Join(strings.Fields(growthText), " "))
			if repository == "" || len(match) != 3 {
				return fmt.Errorf("GitHub Trending row is missing repository or growth")
			}
			expected := map[string]string{"daily": "today", "weekly": "this week", "monthly": "this month"}[period]
			if match[2] != expected || seen[strings.ToLower(repository)] {
				return fmt.Errorf("invalid GitHub Trending period or duplicate repository")
			}
			growth, err := strconv.ParseInt(strings.ReplaceAll(match[1], ",", ""), 10, 64)
			if err != nil {
				return fmt.Errorf("invalid GitHub Trending star growth")
			}
			entries = append(entries, TrendingEntry{Repository: repository, Growth: growth})
			seen[strings.ToLower(repository)] = true
			return nil
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("GitHub Trending contains no recognizable projects")
	}
	return entries, nil
}

func attribute(node *html.Node, name string) string {
	for _, a := range node.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
func hasClass(node *html.Node, name string) bool {
	for _, class := range strings.Fields(attribute(node, "class")) {
		if class == name {
			return true
		}
	}
	return false
}
func nodeText(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	if node.Type == html.ElementNode && (node.Data == "script" || node.Data == "style" || node.Data == "template") {
		return ""
	}
	var b strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(nodeText(child))
		b.WriteByte(' ')
	}
	return b.String()
}
