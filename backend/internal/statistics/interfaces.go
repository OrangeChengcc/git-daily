package statistics

import (
	"context"
)

type Store interface {
	Get(context.Context) (Totals, error)
	RecordVisit(context.Context, string) (Totals, error)
}
