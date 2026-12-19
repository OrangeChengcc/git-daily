package discovery_test

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	trendinghttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/trending"
	"gitdaily/api/internal/contexts/discovery/application/listtrending"

	"github.com/gin-gonic/gin"
)

type trendingFeedXML struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Channel struct {
		Title         string `xml:"title"`
		Link          string `xml:"link"`
		Description   string `xml:"description"`
		Language      string `xml:"language"`
		LastBuildDate string `xml:"lastBuildDate"`
		Items         []struct {
			Title string `xml:"title"`
			Link  string `xml:"link"`
			GUID  struct {
				IsPermaLink string `xml:"isPermaLink,attr"`
				Value       string `xml:",chardata"`
			} `xml:"guid"`
			PubDate     string `xml:"pubDate"`
			Description string `xml:"description"`
		} `xml:"item"`
	} `xml:"channel"`
}

func requestTrendingFeed(handler *trendinghttp.TrendingHandler, period string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/trending/"+period+"/feed.xml", nil)
	ctx.Params = gin.Params{{Key: "period", Value: period}}
	handler.Feed(ctx)
	return recorder
}

func TestTrendingWeeklyFeed(t *testing.T) {
	updatedAt := time.Date(2026, 12, 18, 4, 19, 39, 0, time.UTC)
	fullName := "owner/repo"
	fallbackDescription := "fallback description"
	projects := []listtrending.Project{
		{ID: "owner/repo", FullName: &fullName, Description: "first <desc> & more", Language: "Go"},
		{ID: "another/tool", GitHubDescription: &fallbackDescription},
	}
	board := listtrending.TrendingResult{
		Period: "weekly", Page: 1, PageSize: 15, Total: 2, UpdatedAt: &updatedAt,
		Projects: []listtrending.TrendingProject{
			{Project: projects[0], Growth: 123},
			{Project: projects[1], Growth: 45},
		},
	}
	service := listtrending.New(&currentProjectStore{items: projects}, cachedBoard{board: board}, time.Hour)
	recorder := requestTrendingFeed(trendinghttp.NewTrendingHandler(service, "https://www.gitdaily.cn/"), "weekly")
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", recorder.Code, recorder.Body.String())
	}
	if got, want := recorder.Header().Get("Content-Type"), "application/rss+xml; charset=utf-8"; got != want {
		t.Fatalf("content type = %q, want %q", got, want)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache control = %q", got)
	}

	var feed trendingFeedXML
	if err := xml.Unmarshal(recorder.Body.Bytes(), &feed); err != nil {
		t.Fatalf("invalid RSS XML: %v\n%s", err, recorder.Body.String())
	}
	if feed.Version != "2.0" || feed.Channel.Title != "GitDaily 本周趋势榜" ||
		feed.Channel.Link != "https://www.gitdaily.cn/trending?period=weekly" ||
		feed.Channel.Language != "zh-CN" ||
		feed.Channel.LastBuildDate != "Fri, 18 Dec 2026 04:19:39 GMT" {
		t.Fatalf("unexpected channel: %+v", feed.Channel)
	}
	if len(feed.Channel.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(feed.Channel.Items))
	}
	first := feed.Channel.Items[0]
	if first.Title != "owner/repo" || first.Link != "https://www.gitdaily.cn/projects/owner/repo" ||
		first.GUID.IsPermaLink != "false" || first.GUID.Value != "gitdaily:trending:weekly:2026-W51:owner/repo" ||
		first.PubDate != "Fri, 18 Dec 2026 04:19:39 GMT" {
		t.Fatalf("unexpected first item: %+v", first)
	}
	for _, want := range []string{
		"<p>第 1 名 · 本周新增 123 Star · Go</p>",
		"<p>first &lt;desc&gt; &amp; more</p>",
	} {
		if !strings.Contains(first.Description, want) {
			t.Fatalf("first description missing %q: %q", want, first.Description)
		}
	}
	second := feed.Channel.Items[1]
	if second.Title != "another/tool" || second.Link != "https://www.gitdaily.cn/projects/another/tool" ||
		second.GUID.Value != "gitdaily:trending:weekly:2026-W51:another/tool" {
		t.Fatalf("unexpected second item: %+v", second)
	}
	for _, want := range []string{
		"<p>第 2 名 · 本周新增 45 Star</p>",
		"<p>fallback description</p>",
	} {
		if !strings.Contains(second.Description, want) {
			t.Fatalf("second description missing %q: %q", want, second.Description)
		}
	}
}

func TestTrendingFeedReturnsEmptyChannelBeforeSync(t *testing.T) {
	service := listtrending.New(&currentProjectStore{}, cachedBoard{}, time.Hour)
	recorder := requestTrendingFeed(trendinghttp.NewTrendingHandler(service, "https://www.gitdaily.cn"), "weekly")
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", recorder.Code, recorder.Body.String())
	}
	var feed trendingFeedXML
	if err := xml.Unmarshal(recorder.Body.Bytes(), &feed); err != nil {
		t.Fatalf("invalid RSS XML: %v", err)
	}
	if feed.Version != "2.0" || len(feed.Channel.Items) != 0 || feed.Channel.LastBuildDate != "" {
		t.Fatalf("unexpected empty feed: %+v", feed)
	}
}

func TestTrendingFeedRejectsInvalidPeriod(t *testing.T) {
	recorder := requestTrendingFeed(trendinghttp.NewTrendingHandler(nil, "https://www.gitdaily.cn"), "yearly")
	if recorder.Code != http.StatusBadRequest ||
		recorder.Header().Get("Content-Type") != "application/json" ||
		!strings.Contains(recorder.Body.String(), "无效的趋势查询参数") {
		t.Fatalf("unexpected invalid period response: %d %s", recorder.Code, recorder.Body.String())
	}
}
