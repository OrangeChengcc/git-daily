package initializereadmes

import (
	"context"
	"time"
)

type Batch interface {
	ExecuteInitialBatch(context.Context) (int, error)
}

type UseCase struct {
	batch Batch
}

func New(batch Batch) *UseCase {
	return &UseCase{batch: batch}
}

// Execute drains only never-attempted projects. Retries and normal seven-day
// rotation stay with the hourly worker; an error stops initialization.
func (u *UseCase) Execute(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	for {
		processed, err := u.batch.ExecuteInitialBatch(ctx)
		if err != nil || processed == 0 {
			return err
		}
	}
}
