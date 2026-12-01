package http

import (
	"gitdaily/api/internal/platform/httpx"
	"net/http"
	"strconv"
	"time"
)

func (h *Handler) allowLogin(w http.ResponseWriter, r *http.Request, bucket string) bool {
	retry, err := h.services.AllowLogin.AllowLogin(r.Context(), bucket, h.loginIdentity(r))
	if err != nil {
		w.Header().Set("Retry-After", "5")
		h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用，请稍后重试")
		return false
	}
	if retry > 0 {
		seconds := max(1, int((retry+time.Second-1)/time.Second))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		h.writeError(w, http.StatusTooManyRequests, "登录请求过于频繁，请稍后重试")
		return false
	}
	return true
}

func (h *Handler) loginIdentity(r *http.Request) string {
	return httpx.ClientIdentity(r, h.options.TrustedProxies)
}
