package generatedaily

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"gitdaily/api/internal/contexts/discovery/application/queries/listdaily"
	"gitdaily/api/internal/contexts/discovery/domain"
)

type GenerationResult struct {
	Date    string
	Count   int
	Created bool
}

type Store interface {
	listdaily.Store
	PublishDaily(context.Context, string, func([]domain.DailyCandidate) []string) (GenerationResult, error)
}

type UseCase struct {
	query *listdaily.Handler
	store Store
	now   func() time.Time
}

func New(store Store, cache listdaily.Cache, startDate string, count int) *UseCase {
	return &UseCase{query: listdaily.New(store, cache, startDate, count), store: store, now: time.Now}
}

func (u *UseCase) WithClock(now func() time.Time) *UseCase {
	u.now = now
	u.query.WithClock(now)
	return u
}

func (u *UseCase) Query() *listdaily.Handler { return u.query }

// GenerateToday is the same use case for the scheduler and the one-shot command.
// Reads never generate recommendations or contact GitHub.
func (u *UseCase) GenerateToday(ctx context.Context) (GenerationResult, error) {
	date := u.query.PublicationDate()
	if !u.query.ValidDate(date) {
		return GenerationResult{}, listdaily.ErrInvalidDailyDate
	}
	result, err := u.store.PublishDaily(ctx, date, func(candidates []domain.DailyCandidate) []string {
		return domain.SelectCandidates(candidates, u.query.Count(), rand.Shuffle)
	})
	if err != nil {
		return result, err
	}
	if result.Created {
		if err := u.query.Refresh(ctx, date); err != nil {
			slog.Warn("daily publication cache warmup failed", "date", date, "error", err)
		}
	}
	slog.Info("daily recommendations ready", "date", date, "count", result.Count, "created", result.Created)
	return result, nil
}
