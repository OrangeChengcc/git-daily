package statistics

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (h *Handler) UseSigningKey(key []byte) { h.signingKey = append([]byte(nil), key...) }
func (h *Handler) cookieName() string {
	if strings.HasPrefix(h.origin, "https://") {
		return "__Host-gitdaily-visitor"
	}
	return "gitdaily-visitor"
}
func (h *Handler) signVisit(id, cookie, expiry string) string {
	mac := hmac.New(sha256.New, h.signingKey)
	mac.Write([]byte("gitdaily-visit-v1\x00" + id + "\x00" + cookie + "\x00" + expiry))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func validVisitID(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	b, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	return err == nil && len(b) == 16
}

// VisitToken issues a short-lived proof bound to a document ID and HttpOnly cookie.
// The route shares the POST quota; rotating IDs requires another quota charge.
func (h *Handler) VisitToken(c *gin.Context) {
	w, r := c.Writer, c.Request
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, 403, ErrorResponse{Error: "请求来源无效"})
		return
	}
	id := r.URL.Query().Get("visitId")
	if !validVisitID(id) {
		h.respond(w, 400, ErrorResponse{Error: "无效的访问编号"})
		return
	}
	cookie, err := r.Cookie(h.cookieName())
	if err != nil || len(cookie.Value) != 43 {
		value := make([]byte, 32)
		if _, err := rand.Read(value); err != nil {
			h.respond(w, 503, ErrorResponse{Error: "统计暂时不可用"})
			return
		}
		cookie = &http.Cookie{Name: h.cookieName(), Value: base64.RawURLEncoding.EncodeToString(value), Path: "/", Secure: strings.HasPrefix(h.origin, "https://"), HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 86400}
		http.SetCookie(w, cookie)
	}
	expiry := strconv.FormatInt(time.Now().Add(15*time.Minute).Unix(), 10)
	h.respond(w, 200, VisitTokenResponse{VisitToken: expiry + "." + h.signVisit(id, cookie.Value, expiry)})
}
func (h *Handler) validVisitToken(r *http.Request, id, token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	now := time.Now().Unix()
	if err != nil || expiry < now || expiry > now+900 {
		return false
	}
	cookie, err := r.Cookie(h.cookieName())
	if err != nil || len(cookie.Value) != 43 {
		return false
	}
	expected := h.signVisit(id, cookie.Value, parts[0])
	return hmac.Equal([]byte(expected), []byte(parts[1]))
}

type VisitTokenResponse struct {
	VisitToken string `json:"visitToken"`
}
