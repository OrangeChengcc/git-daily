package listtrending

import (
	"context"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type Store interface {
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
}
type Cache interface {
	Load(context.Context, string) (TrendingResult, error)
}
