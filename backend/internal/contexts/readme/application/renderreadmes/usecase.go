package renderreadmes

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

type Store interface {
	TryLock(context.Context, int32) (func(), bool, error)
	RenderCandidates(context.Context) ([]RenderCandidate, error)
	SaveRender(context.Context, RenderCandidate, string) error
}

type RenderCandidate struct {
	ProjectID   string
	SourceURL   string
	ContentHash string
	Content     string
}

type UseCase struct {
	store      Store
	renderHTML func(content, sourceURL string) (string, error)
}

func New(store Store, renderHTML func(content, sourceURL string) (string, error)) *UseCase {
	return &UseCase{store: store, renderHTML: renderHTML}
}

// Execute backfills existing snapshots and rebuilds outdated renderer
// versions without GitHub calls.
func (u *UseCase) Execute(ctx context.Context) error {
	// Rendering and daily publication use separate advisory lock IDs.
	release, acquired, err := u.store.TryLock(ctx, 714203505)
	if err != nil || !acquired {
		return err
	}
	defer release()
	candidates, err := u.store.RenderCandidates(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		rendered, err := u.renderHTML(candidate.Content, candidate.SourceURL)
		if err == nil {
			err = u.store.SaveRender(ctx, candidate, rendered)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("render README for %s: %w", candidate.ProjectID, err))
		}
	}
	if len(candidates) > 0 {
		slog.Info("README HTML rendering finished", "projects", len(candidates), "failures", len(failures))
	}
	return errors.Join(failures...)
}
