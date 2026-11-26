package http

import (
	"encoding/json"
	"gitdaily/api/internal/adapters/inbound/http/projectview"

	application "gitdaily/api/internal/contexts/discovery/top100/application"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type ProjectResponse = projectview.ProjectResponse
type ErrorResponse = projectview.ErrorResponse

func NewProjectResponse(project application.Project) ProjectResponse {
	return projectview.NewProjectResponse(project)
}

type Top100Handler struct{ service *application.Top100Service }

func NewTop100Handler(service *application.Top100Service) *Top100Handler {
	return &Top100Handler{service: service}
}

func (h *Top100Handler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	page, valid := parseTop100Request(r)
	if !valid {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "无效的 Top100 页码"})
		return
	}
	result, err := h.service.List(r.Context(), page)
	if err != nil {
		slog.Error("read Top100 failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "Top100 数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(newTop100Response(result))
}

type Top100ProjectResponse struct {
	ProjectResponse
	Rank int `json:"rank"`
}

type Top100Response struct {
	Projects    []Top100ProjectResponse `json:"projects"`
	Page        int                     `json:"page"`
	PageSize    int                     `json:"pageSize"`
	Total       int                     `json:"total"`
	Unavailable bool                    `json:"unavailable"`
	UpdatedAt   *time.Time              `json:"updatedAt"`
}

func newTop100Response(result application.Top100Result) Top100Response {
	var items []Top100ProjectResponse
	if result.Projects != nil {
		items = make([]Top100ProjectResponse, len(result.Projects))
		for i, project := range result.Projects {
			items[i] = Top100ProjectResponse{ProjectResponse: NewProjectResponse(project.Project), Rank: project.Rank}
		}
	}
	return Top100Response{Projects: items, Page: result.Page, PageSize: result.PageSize, Total: result.Total, Unavailable: result.Unavailable, UpdatedAt: result.UpdatedAt}
}

func parseTop100Request(r *http.Request) (int, bool) {
	page := 1
	values, exists := r.URL.Query()["page"]
	if exists {
		if len(values) != 1 || values[0] == "" || strings.IndexFunc(values[0], func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			page = 0
		} else {
			page, _ = strconv.Atoi(values[0])
		}
	}
	return page, page >= 1 && page <= application.BoardSize/application.PageSize
}
