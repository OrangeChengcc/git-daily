package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
)

type Options struct {
	AppBaseURL     string
	SessionTTL     time.Duration
	Enabled        bool
	TrustedProxies []netip.Prefix
}

type Handler struct {
	service     *Service
	options     Options
	secure      bool
	sessionName string
	flowName    string
}

func NewHandler(service *Service, options Options) *Handler {
	appURL, _ := url.Parse(options.AppBaseURL)
	secure := appURL != nil && appURL.Scheme == "https"
	sessionName, flowName := "gitdaily_session", "gitdaily_oauth"
	if secure {
		sessionName, flowName = "__Host-gitdaily_session", "__Host-gitdaily_oauth"
	}
	return &Handler{service: service, options: options, secure: secure, sessionName: sessionName, flowName: flowName}
}

// CurrentUser adapts the HTTP cookie to the authentication service. Dependency
// outages preserve the browser cookie; only an invalid session clears it.
func (h *Handler) CurrentUser(w http.ResponseWriter, r *http.Request) (User, error) {
	cookie, err := r.Cookie(h.sessionName)
	if err != nil {
		return User{}, ErrNotFound
	}
	user, err := h.service.CurrentUser(r.Context(), cookie.Value)
	if errors.Is(err, ErrNotFound) {
		h.clearCookie(w, h.sessionName)
	}
	return user, err
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	r.Get("/github", h.Start)
	r.Get("/github/callback", h.Callback)
	r.Get("/me", h.Me)
	r.Post("/logout", h.Logout)
	return r
}

func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	if !h.options.Enabled {
		h.fail(w, r, "unavailable")
		return
	}
	if !h.allowLogin(w, r, "start") {
		return
	}
	result, err := h.service.BeginLogin(r.Context(), r.URL.Query().Get("return_to"))
	if err != nil {
		h.fail(w, r, "unavailable")
		return
	}
	h.setCookie(w, h.flowName, result.BrowserToken, flowTTL)
	http.Redirect(w, r, result.AuthorizationURL, http.StatusFound)
}

func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	if !h.options.Enabled {
		h.fail(w, r, "unavailable")
		return
	}
	if !h.allowLogin(w, r, "callback") {
		return
	}
	browser := ""
	if cookie, err := r.Cookie(h.flowName); err == nil {
		browser = cookie.Value
	}
	previous := ""
	if cookie, err := r.Cookie(h.sessionName); err == nil {
		previous = cookie.Value
	}
	result, err := h.service.CompleteLogin(r.Context(), CompleteLoginInput{
		State: r.URL.Query().Get("state"), BrowserToken: browser, Code: r.URL.Query().Get("code"),
		Denied: r.URL.Query().Get("error") != "", PreviousSession: previous,
	})
	if result.FlowConsumed {
		h.clearCookie(w, h.flowName)
	}
	if err != nil {
		reason := "unavailable"
		var failure *LoginError
		if errors.As(err, &failure) {
			reason = failure.Reason
		}
		h.fail(w, r, reason)
		return
	}
	h.setCookie(w, h.sessionName, result.SessionToken, h.options.SessionTTL)
	http.Redirect(w, r, h.options.AppBaseURL+result.ReturnTo, http.StatusFound)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	var user *User
	found, err := h.CurrentUser(w, r)
	if err != nil && !errors.Is(err, ErrNotFound) {
		h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用")
		return
	}
	if err == nil {
		user = &found
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(AuthResponse{User: user, LoginEnabled: h.options.Enabled})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != h.options.AppBaseURL || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.writeError(w, http.StatusForbidden, "请求来源无效")
		return
	}
	if cookie, err := r.Cookie(h.sessionName); err == nil {
		if err := h.service.Logout(r.Context(), cookie.Value); err != nil {
			h.writeError(w, http.StatusServiceUnavailable, "退出失败，请重试")
			return
		}
	}
	h.clearCookie(w, h.sessionName)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: h.secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds()), Expires: time.Now().Add(ttl),
	})
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Path: "/", HttpOnly: true, Secure: h.secure,
		SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0),
	})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, reason string) {
	http.Redirect(w, r, h.options.AppBaseURL+"/login?error="+reason, http.StatusFound)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
