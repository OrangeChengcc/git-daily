package statistics

import (
	"context"
	"encoding/hex"
	"strings"
)

type Service struct{ store Store }

func NewService(store Store) *Service                      { return &Service{store: store} }
func (s *Service) Get(ctx context.Context) (Totals, error) { return s.store.Get(ctx) }
func (s *Service) RecordVisit(ctx context.Context, id string) (Totals, error) {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return Totals{}, ErrInvalidVisitID
	}
	if decoded, err := hex.DecodeString(strings.ReplaceAll(id, "-", "")); err != nil || len(decoded) != 16 {
		return Totals{}, ErrInvalidVisitID
	}
	return s.store.RecordVisit(ctx, id)
}
