package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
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
	users       Users
	store       Store
	oauth       OAuth
	tokens      TokenStore
	options     Options
	secure      bool
	sessionName string
	flowName    string
}

// CurrentUser resolves the authenticated user for an API request. ErrNotFound
// means that the request has no valid session; other errors indicate that the
// session or user store is unavailable.
func (h *Handler) CurrentUser(w http.ResponseWriter, r *http.Request) (User, error) {
	cookie, err := r.Cookie(h.sessionName)
	if err != nil {
		return User{}, ErrNotFound
	}
	if !validToken(cookie.Value) {
		h.clearCookie(w, h.sessionName)
		return User{}, ErrNotFound
	}
	session, err := h.store.GetSession(r.Context(), cookie.Value)
	if errors.Is(err, ErrNotFound) || err == nil && !session.ExpiresAt.After(time.Now()) {
		h.clearCookie(w, h.sessionName)
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	user, err := h.users.Get(r.Context(), session.UserID)
	if errors.Is(err, ErrNotFound) {
		if deleteErr := h.store.DeleteSession(r.Context(), cookie.Value); deleteErr != nil {
			return User{}, deleteErr
		}
		h.clearCookie(w, h.sessionName)
		return User{}, ErrNotFound
	}
	return user, err
}

func NewHandler(users Users, store Store, oauth OAuth, options Options) *Handler {
	return newHandler(users, store, oauth, nil, options)
}

func NewHandlerWithTokenStore(users Users, store Store, oauth OAuth, tokens TokenStore, options Options) *Handler {
	return newHandler(users, store, oauth, tokens, options)
}

func newHandler(users Users, store Store, oauth OAuth, tokens TokenStore, options Options) *Handler {
	appURL, _ := url.Parse(options.AppBaseURL)
	secure := appURL != nil && appURL.Scheme == "https"
	sessionName, flowName := "gitdaily_session", "gitdaily_oauth"
	if secure {
		sessionName, flowName = "__Host-gitdaily_session", "__Host-gitdaily_oauth"
	}
	return &Handler{users: users, store: store, oauth: oauth, tokens: tokens, options: options, secure: secure, sessionName: sessionName, flowName: flowName}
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
	state, browser, verifier := randomToken(), randomToken(), randomToken()
	flow := Flow{Verifier: verifier, ReturnTo: safeReturnTo(r.URL.Query().Get("return_to"))}
	if err := h.store.SaveFlow(r.Context(), state, browser, flow); err != nil {
		h.fail(w, r, "unavailable")
		return
	}
	h.setCookie(w, h.flowName, browser, flowTTL)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	http.Redirect(w, r, h.oauth.AuthorizationURL(state, challenge), http.StatusFound)
}

func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	if !h.options.Enabled {
		h.fail(w, r, "unavailable")
		return
	}
	if !h.allowLogin(w, r, "callback") {
		return
	}
	state := r.URL.Query().Get("state")
	browser, err := r.Cookie(h.flowName)
	if err != nil || !validToken(state) || !validToken(browser.Value) {
		h.fail(w, r, "expired")
		return
	}
	flow, err := h.store.ConsumeFlow(r.Context(), state, browser.Value)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			h.fail(w, r, "expired")
		} else {
			h.fail(w, r, "unavailable")
		}
		return
	}
	h.clearCookie(w, h.flowName)
	if r.URL.Query().Get("error") != "" {
		h.fail(w, r, "denied")
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" || len(code) > 512 {
		h.fail(w, r, "expired")
		return
	}
	profile, tokenSet, err := h.authenticate(r.Context(), code, flow.Verifier)
	if err != nil {
		var failure *githubAuthError
		if errors.As(err, &failure) {
			slog.Warn("GitHub login failed", "stage", failure.stage, "reason", failure.reason, "upstream_status", failure.status)
			if failure.reason == "missing_public_repo" {
				h.fail(w, r, "scope")
				return
			}
			if failure.reason == "timeout" || failure.reason == "network_error" {
				h.fail(w, r, "github_network")
				return
			}
		} else {
			slog.Warn("GitHub login failed", "reason", "authentication_failed")
		}
		h.fail(w, r, "github")
		return
	}
	user, err := h.users.Upsert(r.Context(), profile)
	if err != nil {
		h.fail(w, r, "unavailable")
		return
	}
	if h.tokens != nil {
		if err := h.tokens.SaveGitHubToken(r.Context(), user.ID, tokenSet); err != nil {
			h.fail(w, r, "unavailable")
			return
		}
	}
	// Replace a previous session on successful sign-in to prevent session fixation.
	if previous, err := r.Cookie(h.sessionName); err == nil && validToken(previous.Value) {
		if err := h.store.DeleteSession(r.Context(), previous.Value); err != nil {
			h.fail(w, r, "unavailable")
			return
		}
	}
	token := randomToken()
	now := time.Now().UTC()
	session := Session{UserID: user.ID, CreatedAt: now, ExpiresAt: now.Add(h.options.SessionTTL)}
	if err := h.store.SaveSession(r.Context(), token, session, h.options.SessionTTL); err != nil {
		h.fail(w, r, "unavailable")
		return
	}
	h.setCookie(w, h.sessionName, token, h.options.SessionTTL)
	http.Redirect(w, r, h.options.AppBaseURL+safeReturnTo(flow.ReturnTo), http.StatusFound)
}

func (h *Handler) authenticate(ctx context.Context, code, verifier string) (Profile, GitHubToken, error) {
	if oauth, ok := h.oauth.(TokenOAuth); ok {
		return oauth.AuthenticateWithToken(ctx, code, verifier)
	}
	profile, err := h.oauth.Authenticate(ctx, code, verifier)
	return profile, GitHubToken{}, err
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	var user *User
	if cookie, err := r.Cookie(h.sessionName); err == nil {
		if !validToken(cookie.Value) {
			h.clearCookie(w, h.sessionName)
		} else {
			session, err := h.store.GetSession(r.Context(), cookie.Value)
			switch {
			case errors.Is(err, ErrNotFound), err == nil && !session.ExpiresAt.After(time.Now()):
				h.clearCookie(w, h.sessionName)
			case err != nil:
				h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用")
				return
			default:
				found, err := h.users.Get(r.Context(), session.UserID)
				if errors.Is(err, ErrNotFound) {
					if err := h.store.DeleteSession(r.Context(), cookie.Value); err != nil {
						h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用")
						return
					}
					h.clearCookie(w, h.sessionName)
				} else if err != nil {
					h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用")
					return
				} else {
					user = &found
				}
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		User         *User `json:"user"`
		LoginEnabled bool  `json:"loginEnabled"`
	}{user, h.options.Enabled})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	// Validate the configured public origin, not forwarded headers supplied by a client.
	if r.Header.Get("Origin") != h.options.AppBaseURL || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.writeError(w, http.StatusForbidden, "请求来源无效")
		return
	}
	if cookie, err := r.Cookie(h.sessionName); err == nil && validToken(cookie.Value) {
		if err := h.store.DeleteSession(r.Context(), cookie.Value); err != nil {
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

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read terminates the process if secure randomness is unavailable.
	return base64.RawURLEncoding.EncodeToString(b)
}

func validToken(token string) bool {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(token) == 43 && len(decoded) == 32
}

func safeReturnTo(value string) string {
	u, err := url.Parse(value)
	if err != nil || len(value) > 2048 || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") ||
		u.IsAbs() || u.Host != "" || strings.ContainsAny(u.Path, "\\\r\n") || strings.HasPrefix(u.Path, "//") ||
		strings.HasPrefix(u.Path, "/api/") || u.Path == "/login" {
		return "/"
	}
	return u.RequestURI()
}
