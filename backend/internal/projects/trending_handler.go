package projects

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

type TrendingHandler struct{ service *OfficialTrendingService }

func NewTrendingHandler(service *OfficialTrendingService) *TrendingHandler {
	return &TrendingHandler{service: service}
}

func (h *TrendingHandler) List(c *gin.Context) {
	w, r := c.Writer, c.Request
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	period := r.URL.Query().Get("period")
	if period == "" {
		period = "daily"
	}
	if !validPeriod(period) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "无效的趋势查询参数"})
		return
	}
	result, err := h.service.List(r.Context(), period)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "趋势数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}
