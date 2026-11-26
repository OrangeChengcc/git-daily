package http

import (
	"encoding/json"
	"errors"
	"gitdaily/api/internal/adapters/inbound/http/projectview"

	application "gitdaily/api/internal/contexts/content/readme/application"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *application.Service }

func NewHandler(service *application.Service) *Handler { return &Handler{service: service} }

func (h *Handler) Detail(c *gin.Context) {
	w, r := c.Writer, c.Request
	request := parseProjectRequest(c)
	format := c.Query("readme")
	if format != "" && format != "full" && format != "html" {
		respond(w, http.StatusBadRequest, ErrorResponse{Error: "无效的 README 格式"})
		return
	}
	detail, err := h.service.Detail(r.Context(), request.projectID(), application.DetailOptions{HTMLOnly: format == "html"})
	switch {
	case errors.Is(err, application.ErrInvalidProjectID):
		respond(w, http.StatusBadRequest, ErrorResponse{Error: "无效的项目编号"})
	case errors.Is(err, application.ErrProjectNotFound):
		respond(w, http.StatusNotFound, ErrorResponse{Error: "项目不存在"})
	case errors.Is(err, application.ErrReadmeUnavailable):
		respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "README 暂时不可用"})
	case err != nil:
		respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "项目详情暂时不可用"})
	default:
		respond(w, http.StatusOK, newDetailResponse(detail))
	}
}

func (h *Handler) Media(c *gin.Context) {
	w, r := c.Writer, c.Request
	request := parseProjectRequest(c)
	media, err := h.service.Media(r.Context(), request.projectID())
	switch {
	case errors.Is(err, application.ErrInvalidProjectID):
		respond(w, http.StatusBadRequest, ErrorResponse{Error: "无效的项目编号"})
	case errors.Is(err, application.ErrProjectNotFound):
		respond(w, http.StatusNotFound, ErrorResponse{Error: "项目不存在"})
	case err != nil:
		respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "README 媒体暂时不可用"})
	default:
		respond(w, http.StatusOK, newMediaResponse(media))
	}
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// ProjectRequest is shared by the detail and README media routes.
type ProjectRequest struct {
	Owner      string
	Repository string
}

func parseProjectRequest(c *gin.Context) ProjectRequest {
	return ProjectRequest{Owner: c.Param("owner"), Repository: c.Param("repo")}
}
func (r ProjectRequest) projectID() string { return r.Owner + "/" + r.Repository }

type ReadmeResponse struct {
	Content     *string   `json:"content,omitempty"`
	HTML        *string   `json:"html"`
	SourceURL   string    `json:"sourceUrl"`
	CommitSHA   string    `json:"commitSha,omitempty"`
	ContentHash string    `json:"contentHash"`
	FetchedAt   time.Time `json:"fetchedAt"`
}

type MediaItemResponse struct {
	Position    int32  `json:"position"`
	Kind        string `json:"kind"`
	URL         string `json:"url"`
	AltText     string `json:"altText,omitempty"`
	Title       string `json:"title,omitempty"`
	Recommended bool   `json:"recommended"`
}

type DetailResponse struct {
	Project      projectview.ProjectResponse `json:"project"`
	Readme       *ReadmeResponse             `json:"readme"`
	ReadmeStatus string                      `json:"readmeStatus"`
}

type MediaResponse struct {
	Media []MediaItemResponse `json:"media"`
}

func newDetailResponse(result application.DetailResult) DetailResponse {
	response := DetailResponse{Project: projectview.NewProjectResponse(result.Project), ReadmeStatus: result.ReadmeStatus}
	if result.Readme != nil {
		value := result.Readme
		readme := ReadmeResponse{HTML: value.HTML, SourceURL: value.SourceURL, CommitSHA: value.CommitSHA, ContentHash: value.ContentHash, FetchedAt: value.FetchedAt}
		if !result.HTMLOnly {
			readme.Content = &value.Content
		}
		response.Readme = &readme
	}
	return response
}

func newMediaResponse(result application.MediaResult) MediaResponse {
	var items []MediaItemResponse
	if result.Media != nil {
		items = make([]MediaItemResponse, len(result.Media))
		for i, item := range result.Media {
			items[i] = MediaItemResponse(item)
		}
	}
	return MediaResponse{Media: items}
}

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
