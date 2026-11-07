package site

import (
	"encoding/json"
	"net/http"
	"time"

	"gitdaily/api/internal/auth"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }
func (h *Handler) Get(c *gin.Context) {
	w, r := c.Writer, c.Request
	result, err := h.service.Get(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "GitHub 仓库信息暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(newRepositoryResponse(result))
}

// Repository and Star queries have no parameters. Star writes validate headers.
type StarRequest struct {
	Origin    string
	FetchSite string
}

func parseStarRequest(r *http.Request) StarRequest {
	return StarRequest{Origin: r.Header.Get("Origin"), FetchSite: r.Header.Get("Sec-Fetch-Site")}
}
func (r StarRequest) validOrigin(expected string) bool {
	return r.Origin == expected && r.FetchSite != "cross-site"
}

type RepositoryResponse struct {
	Repository  string    `json:"repository"`
	HTMLURL     string    `json:"htmlUrl"`
	Stars       int64     `json:"stars"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Unavailable bool      `json:"unavailable"`
}

type StarResponse struct {
	Starred bool `json:"starred"`
}

type StarError struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

func newRepositoryResponse(result RepositorySnapshot) RepositoryResponse {
	return RepositoryResponse(result)
}

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}

type CurrentUserResolver interface {
	CurrentUser(http.ResponseWriter, *http.Request) (auth.User, error)
}
