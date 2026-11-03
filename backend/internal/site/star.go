package site

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/github"
	"gitdaily/api/internal/stars"
)

type CurrentUserResolver interface {
	CurrentUser(http.ResponseWriter, *http.Request) (auth.User, error)
}

type RepositoryStars interface {
	IsStarred(context.Context, string, string) (bool, error)
	Add(context.Context, string, string) error
}

type RepositoryInvalidator interface {
	Invalidate(context.Context) error
}

type StarHandler struct {
	login      CurrentUserResolver
	stars      RepositoryStars
	repository RepositoryInvalidator
	origin     string
}

func NewStarHandler(login CurrentUserResolver, starService RepositoryStars, repository RepositoryInvalidator, origin string) *StarHandler {
	return &StarHandler{login: login, stars: starService, repository: repository, origin: origin}
}

type StarResponse struct {
	Starred bool `json:"starred"`
}

type StarError struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

func (h *StarHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	starred, err := h.stars.IsStarred(r.Context(), user.ID, RepositoryID)
	if err != nil {
		h.starError(w, err)
		return
	}
	h.respond(w, http.StatusOK, StarResponse{Starred: starred})
}

func (h *StarHandler) Put(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, StarError{Code: "origin_rejected", Error: "请求来源无效"})
		return
	}
	user, ok := h.currentUser(w, r)
	if !ok {
		return
	}
	if err := h.stars.Add(r.Context(), user.ID, RepositoryID); err != nil {
		h.starError(w, err)
		return
	}
	// A cache failure must never turn a confirmed GitHub write into a failed Star.
	if h.repository != nil {
		if err := h.repository.Invalidate(r.Context()); err != nil {
			slog.Warn("site repository cache invalidation failed")
		}
	}
	h.respond(w, http.StatusNoContent, nil)
}

func (h *StarHandler) currentUser(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	user, err := h.login.CurrentUser(w, r)
	if errors.Is(err, auth.ErrNotFound) {
		h.respond(w, http.StatusUnauthorized, StarError{Code: "login_required", Error: "请先登录"})
		return auth.User{}, false
	}
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, StarError{Code: "auth_unavailable", Error: "登录服务暂时不可用"})
		return auth.User{}, false
	}
	return user, true
}

func (h *StarHandler) starError(w http.ResponseWriter, err error) {
	var permission github.PermissionError
	var limited *github.RateLimitError
	switch {
	case errors.Is(err, stars.ErrNotConnected):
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
