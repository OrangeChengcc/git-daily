package http

import (
	"encoding/json"
	"gitdaily/api/internal/adapters/inbound/http/projectview"
	application "gitdaily/api/internal/contexts/catalog/projects/application"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *application.Service }

func NewHandler(service *application.Service) *Handler { return &Handler{service: service} }

func (h *Handler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	result, err := h.service.List(r.Context())
	if err != nil {
		slog.Error("list projects failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(projectview.ErrorResponse{Error: "项目数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(NewListResponse(result))
}

type ListResponse struct {
	Projects    []projectview.ProjectResponse `json:"projects"`
	Unavailable bool                          `json:"unavailable"`
}

func NewListResponse(result application.ListResult) ListResponse {
	var items []projectview.ProjectResponse
	if result.Projects != nil {
		items = make([]projectview.ProjectResponse, len(result.Projects))
		for i, project := range result.Projects {
			items[i] = projectview.NewProjectResponse(project)
		}
	}
	return ListResponse{Projects: items, Unavailable: result.Unavailable}
}
