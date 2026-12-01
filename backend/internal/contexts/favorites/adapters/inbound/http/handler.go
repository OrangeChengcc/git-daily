package http

import (
	"encoding/json"
	"errors"
	"gitdaily/api/internal/adapters/inbound/http/projectview"
	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	"gitdaily/api/internal/contexts/favorites/application/favoriteerr"
	"gitdaily/api/internal/contexts/favorites/application/queries/listfavorites"
	"gitdaily/api/internal/contexts/favorites/application/usecases/addfavorite"
	"gitdaily/api/internal/contexts/favorites/application/usecases/removefavorite"
	"gitdaily/api/internal/contexts/favorites/application/usecases/syncfavorites"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"gitdaily/api/internal/platform/httpx"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	favorites *listfavorites.Query
	add       *addfavorite.UseCase
	remove    *removefavorite.UseCase
	sync      *syncfavorites.UseCase
	login     CurrentUserResolver
	origin    string
}

func NewHandler(favorites *listfavorites.Query, add *addfavorite.UseCase, remove *removefavorite.UseCase, sync *syncfavorites.UseCase, login CurrentUserResolver, origin string) *Handler {
	return &Handler{favorites: favorites, add: add, remove: remove, sync: sync, login: login, origin: origin}
}

func (h *Handler) Routes() http.Handler {
	r := httpx.NewRouter()
	h.RegisterRoutes(r.Group(""))
	return r
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/", h.List)
	r.PUT("/", h.Add)
	r.DELETE("/", h.Remove)
	r.POST("/sync", h.Sync)
	r.GET("/projects", h.ListProjects)
	// Both forms are part of the existing mounted-root contract.
	if r.BasePath() != "/" {
		r.GET("", h.List)
		r.PUT("", h.Add)
		r.DELETE("", h.Remove)
	}
}

func (h *Handler) ListProjects(c *gin.Context) {
	user, err := h.currentUser(c.Writer, c.Request)
	if err != nil {
		h.authError(c.Writer, err)
		return
	}
	result, err := h.favorites.ListProjects(c.Request.Context(), user.ID)
	if err != nil {
		h.respond(c.Writer, http.StatusServiceUnavailable, ErrorResponse{Error: "收藏项目暂时不可用"})
		return
	}
	items := make([]projectview.ProjectResponse, 0, len(result.Projects))
	for _, project := range result.Projects {
		items = append(items, projectview.NewProjectResponse(project))
	}
	h.respond(c.Writer, http.StatusOK, ProjectListResponse{Projects: items})
}

type ProjectListResponse struct {
	Projects []projectview.ProjectResponse `json:"projects"`
}

func (h *Handler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	user, err := h.currentUser(w, r)
	if err != nil {
		h.authError(w, err)
		return
	}
	result, err := h.favorites.List(r.Context(), user.ID)
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "收藏暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, newListResponse(result))
}

func (h *Handler) Add(c *gin.Context) {
	h.mutate(c.Writer, c.Request, true)
}

func (h *Handler) Remove(c *gin.Context) {
	h.mutate(c.Writer, c.Request, false)
}

func (h *Handler) Sync(c *gin.Context) {
	w, r := c.Writer, c.Request
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, ErrorResponse{Error: "请求来源无效"})
		return
	}
	user, err := h.currentUser(w, r)
	if err != nil {
		h.authError(w, err)
		return
	}
	if err := h.sync.SyncUser(r.Context(), user.ID); errors.Is(err, favoriteerr.ErrSyncNotConfigured) {
		h.respond(w, http.StatusNotImplemented, ErrorResponse{Error: "GitHub 同步未配置"})
		return
	} else if err != nil {
		h.syncError(w, err)
		return
	}
	h.List(c)
}

func (h *Handler) mutate(w http.ResponseWriter, r *http.Request, add bool) {
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, ErrorResponse{Error: "请求来源无效"})
		return
	}
	user, err := h.currentUser(w, r)
	if err != nil {
		h.authError(w, err)
		return
	}
	request, err := parseMutateRequest(w, r)
	if errors.Is(err, errJSONRequired) {
		h.respond(w, http.StatusUnsupportedMediaType, ErrorResponse{Error: "需要 JSON 请求"})
		return
	}
	if err != nil {
		h.respond(w, http.StatusBadRequest, ErrorResponse{Error: "无效的项目编号"})
		return
	}

	if add {
		err = h.add.Execute(r.Context(), user.ID, request.ProjectID)
	} else {
		err = h.remove.Execute(r.Context(), user.ID, request.ProjectID)
	}
	if errors.Is(err, favoriteerr.ErrProjectNotFound) {
		h.respond(w, http.StatusNotFound, ErrorResponse{Error: "项目不存在"})
		return
	}
	if errors.Is(err, favoriteerr.ErrGitHubNotConnected) {
		h.respond(w, http.StatusConflict, ErrorResponse{Error: "请先连接 GitHub Star 同步"})
		return
	}
	var permission favoritesapi.PermissionError
	if errors.As(err, &permission) {
		h.respond(w, http.StatusForbidden, ErrorResponse{Error: "GitHub 不允许此应用修改该仓库的 Star，请前往 GitHub 操作"})
		return
	}
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "收藏暂时不可用"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) syncError(w http.ResponseWriter, err error) {
	if errors.Is(err, favoriteerr.ErrGitHubNotConnected) {
		h.respond(w, http.StatusConflict, ErrorResponse{Error: "请先连接 GitHub Star 同步"})
		return
	}
	h.respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "GitHub 收藏同步失败"})
}

func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) (identityapi.User, error) {
	return h.login.CurrentUser(w, r)
}

func (h *Handler) authError(w http.ResponseWriter, err error) {
	if errors.Is(err, identityapi.ErrNotFound) {
		h.respond(w, http.StatusUnauthorized, ErrorResponse{Error: "请先登录"})
		return
	}
	h.respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "登录服务暂时不可用"})
}

func (h *Handler) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

var errInvalidProjectRequest = errors.New("invalid project request")
var errJSONRequired = errors.New("JSON request required")

type MutateRequest struct {
	ProjectID string `json:"projectId"`
}

func parseMutateRequest(w http.ResponseWriter, r *http.Request) (MutateRequest, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return MutateRequest{}, errJSONRequired
	}
	var body MutateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(any)) != io.EOF || !validProjectID(body.ProjectID) {
		return MutateRequest{}, errInvalidProjectRequest
	}
	return body, nil
}

func validProjectID(value string) bool {
	parts := strings.Split(value, "/")
	return len(parts) == 2 && validPart(parts[0]) && validPart(parts[1])
}

func validPart(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

type ListResponse struct {
	ProjectIDs []string `json:"projectIds"`
}

func newListResponse(result listfavorites.ListResult) ListResponse {
	return ListResponse{ProjectIDs: result.ProjectIDs}
}

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}

type CurrentUserResolver interface {
	CurrentUser(http.ResponseWriter, *http.Request) (identityapi.User, error)
}
