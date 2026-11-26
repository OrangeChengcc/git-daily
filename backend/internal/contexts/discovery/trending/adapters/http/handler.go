package http

import (
	"encoding/json"
	"gitdaily/api/internal/adapters/inbound/http/projectview"

	application "gitdaily/api/internal/contexts/discovery/trending/application"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type ProjectResponse = projectview.ProjectResponse
type ErrorResponse = projectview.ErrorResponse

func NewProjectResponse(project application.Project) ProjectResponse {
	return projectview.NewProjectResponse(project)
}

type TrendingHandler struct {
	service *application.OfficialTrendingService
}

func NewTrendingHandler(service *application.OfficialTrendingService) *TrendingHandler {
	return &TrendingHandler{service: service}
}

func (h *TrendingHandler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	period, valid := parseTrendingRequest(r)
	if !valid {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "无效的趋势查询参数"})
		return
	}
	result, err := h.service.List(r.Context(), period)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "趋势数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(newTrendingResponse(result))
}

type TrendingProjectResponse struct {
	ProjectResponse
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

func newTrendingResponse(result application.TrendingResult) TrendingResponse {
	var items []TrendingProjectResponse
	if result.Projects != nil {
		items = make([]TrendingProjectResponse, len(result.Projects))
		for i, project := range result.Projects {
			items[i] = TrendingProjectResponse{ProjectResponse: NewProjectResponse(project.Project), Growth: project.Growth, CalculatedAt: project.CalculatedAt}
		}
	}
	return TrendingResponse{Projects: items, Period: result.Period, Page: result.Page, PageSize: result.PageSize, Total: result.Total, Unavailable: result.Unavailable, UpdatedAt: result.UpdatedAt}
}

func parseTrendingRequest(r *http.Request) (string, bool) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "daily"
	}
	return period, application.ValidPeriod(period)
}
