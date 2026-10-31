package projects

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

func (s *Service) Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	result, err := s.List(r.Context())
	if err != nil {
		slog.Error("list projects failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "项目数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}
