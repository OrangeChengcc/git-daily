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
		Description: fmt.Sprintf("GitHub Trending %s热门项目，按官网顺序更新。", info.label),
		Language:    "zh-CN",
	}
	pubDate := ""
	week := "unknown"
	if result.UpdatedAt != nil {
		channel.LastBuildDate = result.UpdatedAt.UTC().Format(http.TimeFormat)
		pubDate = channel.LastBuildDate
		year, weekNumber := result.UpdatedAt.In(feedLocation).ISOWeek()
		week = fmt.Sprintf("%04d-W%02d", year, weekNumber)
	}
	for index, item := range result.Projects {
		channel.Items = append(channel.Items, rssItem{
			Title:       trendingFeedTitle(item),
			Link:        projectPageURL(baseURL, item.ID),
			GUID:        rssGUID{IsPermaLink: "false", Value: fmt.Sprintf("gitdaily:trending:%s:%s:%s", period, week, item.ID)},
			PubDate:     pubDate,
			Description: trendingFeedDescription(index+1, item, info),
		})
	}
	return rssFeed{Version: "2.0", Channel: channel}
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

func trendingFeedDescription(rank int, item listtrending.TrendingProject, info feedPeriodInfo) string {
	summary := fmt.Sprintf("第 %d 名 · %s %d Star", rank, info.growthLabel, item.Growth)
	if language := strings.TrimSpace(item.Language); language != "" {
		summary += " · " + language
	}
	description := strings.TrimSpace(item.Description)
	if description == "" && item.GitHubDescription != nil {
		description = strings.TrimSpace(*item.GitHubDescription)
	}
	var payload strings.Builder
	fmt.Fprintf(&payload, "<p>%s</p>", html.EscapeString(summary))
	if description != "" {
		fmt.Fprintf(&payload, "<p>%s</p>", html.EscapeString(description))
	}
	return payload.String()
}
