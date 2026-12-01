package http

import (
	"encoding/json"
	"errors"
	"gitdaily/api/internal/adapters/inbound/http/projectview"

	"gitdaily/api/internal/contexts/search/application/searchprojects"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *searchprojects.UseCase }

func NewHandler(service *searchprojects.UseCase) *Handler { return &Handler{service: service} }

func (h *Handler) Search(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	request, valid := parseSearchRequest(r)
	if !valid {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "请输入 1–120 个字符的搜索需求"})
		return
	}
	response, err := h.service.Search(r.Context(), request.Query)
	if errors.Is(err, searchprojects.ErrCapacity) {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "搜索请求过于频繁"})
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(ErrorResponse{Error: "搜索暂时不可用，请稍后重试"})
		return
	}
	_ = json.NewEncoder(w).Encode(newSearchResponse(response))
}

type SearchRequest struct{ Query string }

func parseSearchRequest(r *http.Request) (SearchRequest, bool) {
	query := strings.Join(strings.Fields(r.URL.Query().Get("q")), " ")
	valid := utf8.ValidString(query) && utf8.RuneCountInString(query) >= 1 && utf8.RuneCountInString(query) <= 120
	return SearchRequest{Query: query}, valid
}

type HitResponse struct {
	projectview.ProjectResponse
	Score     float64 `json:"score"`
	MatchType string  `json:"matchType"`
}

type SearchResponse struct {
	Query           string        `json:"query"`
	Projects        []HitResponse `json:"projects"`
	Mode            string        `json:"mode"`
	Degraded        bool          `json:"degraded"`
	IndexedProjects int64         `json:"indexedProjects"`
}

func newSearchResponse(result searchprojects.SearchResult) SearchResponse {
	var items []HitResponse
	if result.Projects != nil {
		items = make([]HitResponse, len(result.Projects))
		for i, hit := range result.Projects {
			items[i] = HitResponse{ProjectResponse: projectview.NewProjectResponse(hit.Project), Score: hit.Score, MatchType: hit.MatchType}
		}
	}
	return SearchResponse{Query: result.Query, Projects: items, Mode: result.Mode, Degraded: result.Degraded, IndexedProjects: result.IndexedProjects}
}

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
