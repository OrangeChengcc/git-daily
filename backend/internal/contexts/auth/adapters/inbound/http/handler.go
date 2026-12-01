package http

import (
	"context"
	"encoding/json"
	"errors"
	"gitdaily/api/internal/contexts/auth/application/beginlogin"
	"gitdaily/api/internal/contexts/auth/application/completelogin"
	"gitdaily/api/internal/contexts/auth/application/currentuser"
	"gitdaily/api/internal/contexts/auth/application/identity"
	"gitdaily/api/internal/contexts/auth/application/logout"
	"gitdaily/api/internal/platform/httpx"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
)

type Options struct {
	AppBaseURL     string
	SessionTTL     time.Duration
	Enabled        bool
	TrustedProxies []netip.Prefix
}

type Services struct {
	AllowLogin    LoginRateLimiter
	BeginLogin    *beginlogin.UseCase
	CompleteLogin *completelogin.UseCase
	CurrentUser   *currentuser.UseCase
	Logout        *logout.UseCase
}

type LoginRateLimiter interface {
	AllowLogin(context.Context, string, string) (time.Duration, error)
}

type Handler struct {
	services    Services
	options     Options
	secure      bool
	sessionName string
	flowName    string
}

func NewHandler(services Services, options Options) *Handler {
	appURL, _ := url.Parse(options.AppBaseURL)
	secure := appURL != nil && appURL.Scheme == "https"
	sessionName, flowName := "gitdaily_session", "gitdaily_oauth"
	if secure {
		sessionName, flowName = "__Host-gitdaily_session", "__Host-gitdaily_oauth"
	}
	return &Handler{services: services, options: options, secure: secure, sessionName: sessionName, flowName: flowName}
}

// CurrentUser adapts the HTTP cookie to the authentication service. Dependency
// outages preserve the browser cookie; only an invalid session clears it.
func (h *Handler) CurrentUser(w http.ResponseWriter, r *http.Request) (identity.User, error) {
	cookie, err := r.Cookie(h.sessionName)
	if err != nil {
		return identity.User{}, identity.ErrNotFound
	}
	user, err := h.services.CurrentUser.Execute(r.Context(), cookie.Value)
	if errors.Is(err, identity.ErrNotFound) {
		h.clearCookie(w, h.sessionName)
	}
	return user, err
}

func (h *Handler) Routes() http.Handler {
	r := httpx.NewRouter()
	h.RegisterRoutes(r.Group(""))
	return r
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Content-Type-Options", "nosniff")
		ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	r.GET("/github", h.Start)
	r.GET("/github/callback", h.Callback)
	r.GET("/me", h.Me)
	r.POST("/logout", h.Logout)
}

func (h *Handler) Start(c *gin.Context) {
	w, r := c.Writer, c.Request
	if !h.options.Enabled {
		h.fail(w, r, "unavailable")
		return
	}
	if !h.allowLogin(w, r, "start") {
		return
	}
	request := parseLoginRequest(r)
	result, err := h.services.BeginLogin.Execute(r.Context(), request.ReturnTo)
	if err != nil {
		h.fail(w, r, "unavailable")
		return
	}
	h.setCookie(w, h.flowName, result.BrowserToken, identity.FlowTTL)
	http.Redirect(w, r, result.AuthorizationURL, http.StatusFound)
}

func (h *Handler) Callback(c *gin.Context) {
	w, r := c.Writer, c.Request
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
	request := parseCallbackRequest(r)
	result, err := h.services.CompleteLogin.Execute(r.Context(), identity.CompleteLoginInput{
		State: request.State, BrowserToken: browser, Code: request.Code,
		Denied: request.Denied, PreviousSession: previous,
	})
	if result.FlowConsumed {
		h.clearCookie(w, h.flowName)
	}
	if err != nil {
		reason := "unavailable"
		var failure *identity.LoginError
		if errors.As(err, &failure) {
			reason = failure.Reason
		}
		h.fail(w, r, reason)
		return
	}
	h.setCookie(w, h.sessionName, result.SessionToken, h.options.SessionTTL)
	http.Redirect(w, r, h.options.AppBaseURL+result.ReturnTo, http.StatusFound)
}

func (h *Handler) Me(c *gin.Context) {
	w, r := c.Writer, c.Request
	var user *identity.User
	found, err := h.CurrentUser(w, r)
	if err != nil && !errors.Is(err, identity.ErrNotFound) {
		h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用")
		return
	}
	if err == nil {
		user = &found
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(newAuthResponse(user, h.options.Enabled))
}

func (h *Handler) Logout(c *gin.Context) {
	w, r := c.Writer, c.Request
	if r.Header.Get("Origin") != h.options.AppBaseURL || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.writeError(w, http.StatusForbidden, "请求来源无效")
		return
	}
	if cookie, err := r.Cookie(h.sessionName); err == nil {
		if err := h.services.Logout.Execute(r.Context(), cookie.Value); err != nil {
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
	_ = json.NewEncoder(w).Encode(ErrorResponse{Error: message})
}

// Me and Logout have no query/body parameters; session cookies stay in Handler.
type LoginRequest struct{ ReturnTo string }
type CallbackRequest struct {
	State  string
	Code   string
	Denied bool
}

func parseLoginRequest(r *http.Request) LoginRequest {
	return LoginRequest{ReturnTo: r.URL.Query().Get("return_to")}
}
func parseCallbackRequest(r *http.Request) CallbackRequest {
	return CallbackRequest{State: r.URL.Query().Get("state"), Code: r.URL.Query().Get("code"), Denied: r.URL.Query().Get("error") != ""}
}

type UserResponse struct {
	ID                 string    `json:"id"`
	RegistrationNumber int64     `json:"registrationNumber"`
	GitHubID           int64     `json:"githubId"`
	GitHubLogin        string    `json:"githubLogin"`
	DisplayName        *string   `json:"displayName"`
	AvatarURL          *string   `json:"avatarUrl"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
	LastLoginAt        time.Time `json:"lastLoginAt"`
}

type AuthResponse struct {
	User         *UserResponse `json:"user"`
	LoginEnabled bool          `json:"loginEnabled"`
}

func newAuthResponse(user *identity.User, enabled bool) AuthResponse {
	result := AuthResponse{LoginEnabled: enabled}
	if user != nil {
		response := UserResponse(*user)
		result.User = &response
	}
	return result
}

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
