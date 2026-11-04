package search

import (
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

func (s *Service) Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	query := strings.Join(strings.Fields(r.URL.Query().Get("q")), " ")
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) < 1 || utf8.RuneCountInString(query) > 120 {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "请输入 1–120 个字符的搜索需求"})
		return
	}
	response, err := s.Search(r.Context(), query)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "搜索暂时不可用，请稍后重试"})
		return
	}
	_ = json.NewEncoder(w).Encode(response)
}
func (s *Service) Inspirations(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	rows, err := s.q.ListActiveSearchInspirations(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "灵感暂时不可用"})
		return
	}
	type item struct {
		ID          int64  `json:"id"`
		Label       string `json:"label"`
		Query       string `json:"query"`
		Lane        int16  `json:"lane"`
		Position    int32  `json:"position"`
		Highlighted bool   `json:"highlighted"`
	}
	items := make([]item, 0, len(rows))
	for _, v := range rows {
		items = append(items, item{v.ID, v.Label, v.SearchQuery, v.Lane, v.Position, v.IsHighlighted})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}
