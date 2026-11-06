package statistics

import (
	"context"
)

type Store interface {
	Get(context.Context) (Totals, error)
	IncrementVisit(context.Context) error
}

type VisitClaim struct {
	key   string
	owner string
}

type VisitDeduplicator interface {
	Acquire(context.Context, string) (VisitClaim, bool, error)
	Release(context.Context, VisitClaim) error
}

type Cache interface {
	Get(context.Context) (Totals, bool)
	Set(context.Context, Totals)
}
