package statistics

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	origin  string
}

func NewHandler(service *Service, origin string) *Handler {
	return &Handler{service: service, origin: origin}
}

func (h *Handler) Get(c *gin.Context) {
	w, r := c.Writer, c.Request
	totals, err := h.service.Get(r.Context())
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "统计暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, totals)
}

func (h *Handler) RecordVisit(c *gin.Context) {
	w, r := c.Writer, c.Request
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, map[string]string{"error": "请求来源无效"})
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		h.respond(w, http.StatusUnsupportedMediaType, map[string]string{"error": "需要 JSON 请求"})
		return
	}
	var body recordVisitRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		h.respond(w, http.StatusBadRequest, map[string]string{"error": "无效的访问编号"})
		return
	}
	if decoder.Decode(new(any)) != io.EOF {
		h.respond(w, http.StatusBadRequest, map[string]string{"error": "无效的访问编号"})
		return
	}
	totals, err := h.service.RecordVisit(r.Context(), body.VisitID)
	if errors.Is(err, ErrInvalidVisitID) {
		h.respond(w, http.StatusBadRequest, map[string]string{"error": "无效的访问编号"})
		return
	}
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "统计暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, totals)
}

func (h *Handler) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
