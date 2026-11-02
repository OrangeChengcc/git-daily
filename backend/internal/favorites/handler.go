package favorites

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/github"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	store  *Repository
	sync   *SyncService
	login  *auth.Handler
	origin string
}

func NewHandler(store *Repository, login *auth.Handler, origin string) *Handler {
	return &Handler{store: store, login: login, origin: origin}
}

func NewHandlerWithSync(store *Repository, sync *SyncService, login *auth.Handler, origin string) *Handler {
	return &Handler{store: store, sync: sync, login: login, origin: origin}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Put("/", h.Add)
	r.Delete("/", h.Remove)
	r.Post("/sync", h.Sync)
	return r
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	user, err := h.currentUser(w, r)
	if err != nil {
		h.authError(w, err)
		return
	}
	ids, err := h.store.List(r.Context(), user.ID)
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "收藏暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, ListResponse{ProjectIDs: ids})
}

func (h *Handler) Add(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, true)
}

func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	h.mutate(w, r, false)
}

func (h *Handler) Sync(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, map[string]string{"error": "请求来源无效"})
		return
	}
	user, err := h.currentUser(w, r)
	if err != nil {
		h.authError(w, err)
		return
	}
	if h.sync == nil {
		h.respond(w, http.StatusNotImplemented, map[string]string{"error": "GitHub 同步未配置"})
		return
	}
	if err := h.sync.SyncUser(r.Context(), user.ID); err != nil {
		h.syncError(w, err)
		return
	}
	h.List(w, r)
}

func (h *Handler) mutate(w http.ResponseWriter, r *http.Request, add bool) {
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, map[string]string{"error": "请求来源无效"})
		return
	}
	user, err := h.currentUser(w, r)
	if err != nil {
		h.authError(w, err)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		h.respond(w, http.StatusUnsupportedMediaType, map[string]string{"error": "需要 JSON 请求"})
		return
	}
	var body struct {
		ProjectID string `json:"projectId"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(any)) != io.EOF || !validProjectID(body.ProjectID) {
		h.respond(w, http.StatusBadRequest, map[string]string{"error": "无效的项目编号"})
		return
	}
	if h.sync != nil {
		if add {
			err = h.sync.Add(r.Context(), user.ID, body.ProjectID)
		} else {
			err = h.sync.Remove(r.Context(), user.ID, body.ProjectID)
		}
	} else if add {
		err = h.store.Add(r.Context(), user.ID, body.ProjectID)
	} else {
		err = h.store.Remove(r.Context(), user.ID, body.ProjectID)
	}
	if errors.Is(err, ErrProjectNotFound) {
		h.respond(w, http.StatusNotFound, map[string]string{"error": "项目不存在"})
		return
	}
	if errors.Is(err, ErrGitHubNotConnected) {
		h.respond(w, http.StatusConflict, map[string]string{"error": "请先连接 GitHub Star 同步"})
		return
	}
	var permission github.PermissionError
	if errors.As(err, &permission) {
		h.respond(w, http.StatusForbidden, map[string]string{"error": "GitHub 不允许此应用修改该仓库的 Star，请前往 GitHub 操作"})
		return
	}
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "收藏暂时不可用"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) syncError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrGitHubNotConnected) {
		h.respond(w, http.StatusConflict, map[string]string{"error": "请先连接 GitHub Star 同步"})
		return
	}
	h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "GitHub 收藏同步失败"})
}

func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) (auth.User, error) {
	return h.login.CurrentUser(w, r)
}

func (h *Handler) authError(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrNotFound) {
		h.respond(w, http.StatusUnauthorized, map[string]string{"error": "请先登录"})
		return
	}
	h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "登录服务暂时不可用"})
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

func (h *Handler) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
