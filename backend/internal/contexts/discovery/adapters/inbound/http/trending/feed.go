package http

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gitdaily/api/internal/adapters/inbound/http/projectview"
	"gitdaily/api/internal/contexts/discovery/application/listtrending"

	"github.com/gin-gonic/gin"
)

var feedLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type feedPeriodInfo struct {
	label       string
	growthLabel string
}

var feedPeriods = map[string]feedPeriodInfo{
	"daily":   {label: "今日", growthLabel: "今日新增"},
	"weekly":  {label: "本周", growthLabel: "本周新增"},
	"monthly": {label: "本月", growthLabel: "本月新增"},
}

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	Language      string    `xml:"language"`
	LastBuildDate string    `xml:"lastBuildDate,omitempty"`
	Items         []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	GUID        rssGUID `xml:"guid"`
	PubDate     string  `xml:"pubDate,omitempty"`
	Description string  `xml:"description"`
}

type rssGUID struct {
	IsPermaLink string `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

func (h *TrendingHandler) Feed(c *gin.Context) {
	w, r := c.Writer, c.Request
	period := c.Param("period")
	if !listtrending.ValidPeriod(period) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(projectview.ErrorResponse{Error: "无效的趋势查询参数"})
		return
	}
	result, err := h.service.List(r.Context(), period)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(projectview.ErrorResponse{Error: "趋势数据暂时不可用"})
		return
	}
	payload, err := xml.MarshalIndent(newTrendingFeed(period, result, h.baseURL), "", "  ")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(projectview.ErrorResponse{Error: "趋势订阅生成失败"})
		return
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(payload)
	_, _ = w.Write([]byte("\n"))
}

func newTrendingFeed(period string, result listtrending.TrendingResult, baseURL string) rssFeed {
	info := feedPeriods[period]
	channel := rssChannel{
		Title:       fmt.Sprintf("GitDaily %s趋势榜", info.label),
		Link:        baseURL + "/trending?period=" + url.QueryEscape(period),
		Description: fmt.Sprintf("GitHub Trending %s热门项目，每期按官网顺序收录最多 15 个榜单项目。", info.label),
		Language:    "zh-CN",
	}
	if result.UpdatedAt == nil || len(result.Projects) == 0 {
		return rssFeed{Version: "2.0", Channel: channel}
	}
	edition := feedEdition(period, *result.UpdatedAt)
	builtAt := result.UpdatedAt.UTC().Format(http.TimeFormat)
	channel.LastBuildDate = builtAt
	channel.Items = []rssItem{{
		Title:       fmt.Sprintf("GitDaily %s趋势榜 · %s", info.label, edition),
		Link:        channel.Link,
		GUID:        rssGUID{IsPermaLink: "false", Value: fmt.Sprintf("gitdaily:trending:%s:%s", period, edition)},
		PubDate:     builtAt,
		Description: trendingFeedDescription(baseURL, result.Projects, info),
	}}
	return rssFeed{Version: "2.0", Channel: channel}
}

func feedEdition(period string, updatedAt time.Time) string {
	local := updatedAt.In(feedLocation)
	switch period {
	case "daily":
		return local.Format("2006-01-02")
	case "monthly":
		return local.Format("2006-01")
	default:
		year, week := local.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", year, week)
	}
}

func trendingFeedTitle(item listtrending.TrendingProject) string {
	if item.FullName != nil && strings.TrimSpace(*item.FullName) != "" {
		return strings.TrimSpace(*item.FullName)
	}
	return item.ID
}

func projectPageURL(baseURL, projectID string) string {
	parts := strings.Split(projectID, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return baseURL + "/projects/" + strings.Join(parts, "/")
}

func trendingFeedDescription(baseURL string, projects []listtrending.TrendingProject, info feedPeriodInfo) string {
	var payload strings.Builder
	payload.WriteString("<ol>")
	for _, item := range projects {
		title := trendingFeedTitle(item)
		link := projectPageURL(baseURL, item.ID)
		fmt.Fprintf(&payload, `<li><a href="%s">%s</a> · %s %d Star`,
			html.EscapeString(link), html.EscapeString(title), info.growthLabel, item.Growth)
		if language := strings.TrimSpace(item.Language); language != "" {
			fmt.Fprintf(&payload, " · %s", html.EscapeString(language))
		}
		description := strings.TrimSpace(item.Description)
		if description == "" && item.GitHubDescription != nil {
			description = strings.TrimSpace(*item.GitHubDescription)
		}
		if description != "" {
			fmt.Fprintf(&payload, "<p>%s</p>", html.EscapeString(description))
		}
		payload.WriteString("</li>")
	}
	payload.WriteString("</ol>")
	return payload.String()
}
