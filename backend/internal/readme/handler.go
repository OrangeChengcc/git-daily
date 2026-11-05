package readme

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "owner") + "/" + chi.URLParam(r, "repo")
	detail, err := h.service.Detail(r.Context(), id)
	switch {
	case errors.Is(err, ErrInvalidProjectID):
		respond(w, http.StatusBadRequest, map[string]string{"error": "无效的项目编号"})
	case errors.Is(err, ErrProjectNotFound):
		respond(w, http.StatusNotFound, map[string]string{"error": "项目不存在"})
	case errors.Is(err, ErrReadmeUnavailable):
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "README 暂时不可用"})
	case err != nil:
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "项目详情暂时不可用"})
	default:
		respond(w, http.StatusOK, detail)
	}
}

func (h *Handler) Media(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "owner") + "/" + chi.URLParam(r, "repo")
	media, err := h.service.Media(r.Context(), id)
	switch {
	case errors.Is(err, ErrInvalidProjectID):
		respond(w, http.StatusBadRequest, map[string]string{"error": "无效的项目编号"})
	case err != nil:
		respond(w, http.StatusServiceUnavailable, map[string]string{"error": "README 媒体暂时不可用"})
	default:
		respond(w, http.StatusOK, media)
	}
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
