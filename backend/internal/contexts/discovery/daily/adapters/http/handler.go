package http

import (
	"encoding/json"
	"errors"
	"gitdaily/api/internal/adapters/inbound/http/projectview"

	application "gitdaily/api/internal/contexts/discovery/daily/application"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

type ProjectResponse = projectview.ProjectResponse
type ErrorResponse = projectview.ErrorResponse

func NewProjectResponse(project application.Project) ProjectResponse {
	return projectview.NewProjectResponse(project)
}

type DailyHandler struct{ service *application.DailyService }

func NewDailyHandler(service *application.DailyService) *DailyHandler {
	return &DailyHandler{service: service}
}

func (h *DailyHandler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	date := ""
	if values, exists := r.URL.Query()["date"]; exists {
		if len(values) != 1 || values[0] == "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "推荐日期无效"})
			return
		}
		date = values[0]
	}
	result, err := h.service.List(r.Context(), date)
	if errors.Is(err, application.ErrInvalidDailyDate) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "推荐日期无效"})
		return
	}
	if err != nil {
		slog.Error("daily recommendation read failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "每日推荐暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(newDailyResponse(result))
}

type DailyResponse struct {
	Date        string            `json:"date"`
	Today       string            `json:"today"`
	StartDate   string            `json:"startDate"`
	Projects    []ProjectResponse `json:"projects"`
	Unavailable bool              `json:"unavailable"`
}

func newDailyResponse(result application.DailyResult) DailyResponse {
	items := make([]ProjectResponse, 0, len(result.Projects))
	for _, project := range result.Projects {
		items = append(items, NewProjectResponse(project))
	}
	return DailyResponse{Date: result.Date, Today: result.Today, StartDate: result.StartDate, Projects: items, Unavailable: result.Unavailable}
}
