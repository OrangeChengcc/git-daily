package listtop100

import (
	"context"
	"errors"
	"fmt"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	"golang.org/x/sync/singleflight"
)

const (
	BoardSize       = 100
	PageSize        = 20
	RefreshInterval = 7 * 24 * time.Hour
)

type Store interface {
	ProjectRecordsByIDs(context.Context, []string) ([]catalogapi.ProjectRecord, error)
}

// BoardStore holds only ordered project IDs and the ranking acquisition time.
type BoardStore interface {
	Load(context.Context) (Board, error)
}

type Handler struct {
	store  Store
	boards BoardStore
	now    func() time.Time
	reads  singleflight.Group
}

func New(store Store, boards BoardStore) *Handler {
	return &Handler{store: store, boards: boards, now: time.Now}
}

func (h *Handler) ConfigureTiming(now func() time.Time) {
	if now != nil {
		h.now = now
	}
}

func (h *Handler) List(ctx context.Context, page int) (Top100Result, error) {
	if page < 1 || page > BoardSize/PageSize {
		return Top100Result{}, fmt.Errorf("invalid Top100 page")
	}
	call := h.reads.DoChan(fmt.Sprintf("page:%d", page), func() (any, error) {
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return h.listOnce(readCtx, page)
	})
	select {
	case <-ctx.Done():
		return Top100Result{}, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return Top100Result{}, result.Err
		}
		return result.Val.(Top100Result), nil
	}
}

func (h *Handler) listOnce(ctx context.Context, page int) (Top100Result, error) {
	result := Top100Result{Projects: []Top100Project{}, Page: page, PageSize: PageSize}
	board, err := h.boards.Load(ctx)
	if errors.Is(err, ErrNotFound) {
		result.Page = 1
		result.Unavailable = true
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.Total = len(board.ProjectIDs)
	result.UpdatedAt = &board.FetchedAt
	result.Unavailable = h.now().Sub(board.FetchedAt) >= RefreshInterval
	start := (page - 1) * PageSize
	ids := board.ProjectIDs[start : start+PageSize]
	records, err := h.store.ProjectRecordsByIDs(ctx, ids)
	if err != nil {
		return result, err
	}
	byID := make(map[string]Project, len(records))
	for _, record := range records {
		byID[record.Project.ID] = record.Project
		result.Unavailable = result.Unavailable || record.SyncFailed || !record.Project.DataAvailable
	}
	for index, id := range ids {
		project, exists := byID[id]
		if !exists {
			// Retain rank numbers without exposing hidden repository identifiers.
			result.Unavailable = true
			continue
		}
		result.Projects = append(result.Projects, Top100Project{Project: project, Rank: start + index + 1})
	}
	return result, nil
}
