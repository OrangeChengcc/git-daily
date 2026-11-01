package statistics

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
)

type Handler struct {
	store  Store
	origin string
}

func NewHandler(store Store, origin string) *Handler { return &Handler{store: store, origin: origin} }

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	totals, err := h.store.Get(r.Context())
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, map[string]string{"error": "统计暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, totals)
}

func (h *Handler) RecordVisit(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, map[string]string{"error": "请求来源无效"})
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		h.respond(w, http.StatusUnsupportedMediaType, map[string]string{"error": "需要 JSON 请求"})
		return
	}
	var body struct {
		VisitID string `json:"visitId"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		h.respond(w, http.StatusBadRequest, map[string]string{"error": "无效的访问编号"})
		return
	}
	var id pgtype.UUID
	if len(body.VisitID) != 36 || id.Scan(body.VisitID) != nil || !id.Valid || decoder.Decode(new(any)) != io.EOF {
		h.respond(w, http.StatusBadRequest, map[string]string{"error": "无效的访问编号"})
		return
	}
	totals, err := h.store.RecordVisit(r.Context(), body.VisitID)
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
