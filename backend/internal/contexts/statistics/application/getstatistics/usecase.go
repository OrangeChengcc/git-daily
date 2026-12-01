package getstatistics

import "context"

type Totals struct {
	TotalVisits          int64
	TotalRegisteredUsers int64
}

type Store interface {
	Get(context.Context) (Totals, error)
}

type Cache interface {
	Get(context.Context) (Totals, bool)
	Set(context.Context, Totals)
}

type UseCase struct {
	store Store
	cache Cache
}

func New(store Store, cache Cache) *UseCase {
	return &UseCase{store: store, cache: cache}
}

func (u *UseCase) Execute(ctx context.Context) (Totals, error) {
	if u.cache != nil {
		if totals, ok := u.cache.Get(ctx); ok {
			return totals, nil
		}
	}
	return u.Refresh(ctx)
}

// Refresh bypasses the cached snapshot after a committed write so the writer
// sees its own visit and later reads observe the fresh totals.
func (u *UseCase) Refresh(ctx context.Context) (Totals, error) {
	totals, err := u.store.Get(ctx)
	if err != nil {
		return Totals{}, err
	}
	if u.cache != nil {
		u.cache.Set(ctx, totals)
	}
	return totals, nil
}
