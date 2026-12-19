package http

import (
	"encoding/json"
	"gitdaily/api/internal/adapters/inbound/http/projectview"

	"gitdaily/api/internal/contexts/discovery/application/listtrending"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type TrendingHandler struct {
	service *listtrending.Handler
	baseURL string
}

func NewTrendingHandler(service *listtrending.Handler, baseURL string) *TrendingHandler {
	return &TrendingHandler{service: service, baseURL: strings.TrimRight(baseURL, "/")}
}

func (h *TrendingHandler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	period, valid := parseTrendingRequest(r)
	if !valid {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(projectview.ErrorResponse{Error: "无效的趋势查询参数"})
		return
	}
	result, err := h.service.List(r.Context(), period)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(projectview.ErrorResponse{Error: "趋势数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(newTrendingResponse(result))
}

type TrendingProjectResponse struct {
	projectview.ProjectResponse
	Growth       int64     `json:"growth"`
	CalculatedAt time.Time `json:"calculatedAt"`
}

type TrendingResponse struct {
	Projects    []TrendingProjectResponse `json:"projects"`
	Period      string                    `json:"period"`
	Page        int                       `json:"page"`
	PageSize    int                       `json:"pageSize"`
	Total       int                       `json:"total"`
	Unavailable bool                      `json:"unavailable"`
	UpdatedAt   *time.Time                `json:"updatedAt"`
}

func newTrendingResponse(result listtrending.TrendingResult) TrendingResponse {
	var items []TrendingProjectResponse
	if result.Projects != nil {
		items = make([]TrendingProjectResponse, len(result.Projects))
		for i, project := range result.Projects {
			items[i] = TrendingProjectResponse{ProjectResponse: projectview.NewProjectResponse(project.Project), Growth: project.Growth, CalculatedAt: project.CalculatedAt}
		}
	}
	return TrendingResponse{Projects: items, Period: result.Period, Page: result.Page, PageSize: result.PageSize, Total: result.Total, Unavailable: result.Unavailable, UpdatedAt: result.UpdatedAt}
}

func parseTrendingRequest(r *http.Request) (string, bool) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "daily"
	}
	return period, listtrending.ValidPeriod(period)
}
