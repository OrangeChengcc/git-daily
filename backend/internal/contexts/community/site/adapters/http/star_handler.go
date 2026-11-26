package http

import (
	"encoding/json"
	"errors"
	identityapi "gitdaily/api/internal/contexts/identity/api"
	"gitdaily/api/internal/contracts/github"

	application "gitdaily/api/internal/contexts/community/site/application"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type StarHandler struct {
	login   CurrentUserResolver
	service *application.StarService
	origin  string
}

func NewStarHandler(login CurrentUserResolver, service *application.StarService, origin string) *StarHandler {
	return &StarHandler{login: login, service: service, origin: origin}
}

func (h *StarHandler) Get(c *gin.Context) {
	w, r := c.Writer, c.Request
	user, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	starred, err := h.service.Get(r.Context(), user.ID)
	if err != nil {
		h.starError(w, err)
		return
	}
	h.respond(w, http.StatusOK, StarResponse{Starred: starred})
}

func (h *StarHandler) Put(c *gin.Context) {
	w, r := c.Writer, c.Request
	request := parseStarRequest(r)
	if !request.validOrigin(h.origin) {
		h.respond(w, http.StatusForbidden, StarError{Code: "origin_rejected", Error: "请求来源无效"})
		return
	}
	user, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	if err := h.service.Star(r.Context(), user.ID); err != nil {
		h.starError(w, err)
		return
	}
	h.respond(w, http.StatusNoContent, nil)
}

func (h *StarHandler) currentUser(w http.ResponseWriter, r *http.Request) (identityapi.User, bool) {
	user, err := h.login.CurrentUser(w, r)
	if errors.Is(err, identityapi.ErrNotFound) {
		h.respond(w, http.StatusUnauthorized, StarError{Code: "login_required", Error: "请先登录"})
		return identityapi.User{}, false
	}
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, StarError{Code: "auth_unavailable", Error: "登录服务暂时不可用"})
		return identityapi.User{}, false
	}
	return user, true
}

func (h *StarHandler) starError(w http.ResponseWriter, err error) {
	var permission github.PermissionError
	var limited *github.RateLimitError
	switch {
	case errors.Is(err, identityapi.ErrNotConnected):
		h.respond(w, http.StatusConflict, StarError{Code: "github_reauthorization_required", Error: "请重新连接 GitHub"})
	case errors.As(err, &permission):
		h.respond(w, http.StatusConflict, StarError{Code: "github_permission_required", Error: "GitHub 授权不足，请重新授权"})
	case errors.As(err, &limited):
		seconds := max(1, int(math.Ceil(time.Until(limited.RetryAt).Seconds())))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		h.respond(w, http.StatusTooManyRequests, StarError{Code: "github_rate_limited", Error: "GitHub 请求过于频繁，请稍后重试"})
	default:
		h.respond(w, http.StatusServiceUnavailable, StarError{Code: "github_unavailable", Error: "GitHub 暂时不可用，请重试"})
	}
}

func (h *StarHandler) respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if value != nil {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}
