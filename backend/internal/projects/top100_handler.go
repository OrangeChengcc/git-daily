package projects

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type Top100Handler struct{ service *Top100Service }

func NewTop100Handler(service *Top100Service) *Top100Handler { return &Top100Handler{service: service} }

func (h *Top100Handler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	page := 1
	values, exists := r.URL.Query()["page"]
	if exists {
		if len(values) != 1 || values[0] == "" || strings.IndexFunc(values[0], func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			page = 0
		} else {
			page, _ = strconv.Atoi(values[0])
		}
	}
	if page < 1 || page > top100Limit/top100PageSize {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "无效的 Top100 页码"})
		return
	}
	result, err := h.service.List(r.Context(), page)
	if err != nil {
		slog.Error("read Top100 failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Top100 数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}
