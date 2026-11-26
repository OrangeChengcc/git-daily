package http

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	application "gitdaily/api/internal/contexts/analytics/statistics/application"
	"io"
	"mime"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service    *application.Service
	origin     string
	signingKey []byte
}

func NewHandler(service *application.Service, origin string) *Handler {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return &Handler{service: service, origin: origin, signingKey: key}
}

func (h *Handler) Get(c *gin.Context) {
	w, r := c.Writer, c.Request
	totals, err := h.service.Get(r.Context())
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "统计暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, newTotalsResponse(totals))
}

func (h *Handler) RecordVisit(c *gin.Context) {
	w, r := c.Writer, c.Request
	if r.Header.Get("Origin") != h.origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		h.respond(w, http.StatusForbidden, ErrorResponse{Error: "请求来源无效"})
		return
	}
	request, err := parseRecordVisitRequest(w, r)
	if errors.Is(err, errJSONRequired) {
		h.respond(w, http.StatusUnsupportedMediaType, ErrorResponse{Error: "需要 JSON 请求"})
		return
	}
	if err != nil {
		h.respond(w, http.StatusBadRequest, ErrorResponse{Error: "无效的访问编号"})
		return
	}

	if !validVisitID(request.VisitID) {
		h.respond(w, 400, ErrorResponse{Error: "无效的访问编号"})
		return
	}
	if !h.validVisitToken(r, request.VisitID, request.VisitToken) {
		h.respond(w, 403, ErrorResponse{Error: "访问凭证无效或已过期"})
		return
	}
	totals, err := h.service.RecordVisit(r.Context(), request.VisitID)
	if errors.Is(err, application.ErrInvalidVisitID) {
		h.respond(w, http.StatusBadRequest, ErrorResponse{Error: "无效的访问编号"})
		return
	}
	if err != nil {
		h.respond(w, http.StatusServiceUnavailable, ErrorResponse{Error: "统计暂时不可用"})
		return
	}
	h.respond(w, http.StatusOK, newTotalsResponse(totals))
}

func (h *Handler) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

var errJSONRequired = errors.New("JSON request required")

type RecordVisitRequest struct {
	VisitID    string `json:"visitId"`
	VisitToken string `json:"visitToken"`
}

func parseRecordVisitRequest(w http.ResponseWriter, r *http.Request) (RecordVisitRequest, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return RecordVisitRequest{}, errJSONRequired
	}
	var body RecordVisitRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || decoder.Decode(new(any)) != io.EOF {
		return RecordVisitRequest{}, application.ErrInvalidVisitID
	}
	return body, nil
}

type TotalsResponse struct {
	TotalVisits          int64 `json:"totalVisits"`
	TotalRegisteredUsers int64 `json:"totalRegisteredUsers"`
}

func newTotalsResponse(result application.Totals) TotalsResponse { return TotalsResponse(result) }

// ErrorResponse is the public error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
