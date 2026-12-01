// Package favoritesapi is the published language of the favorites context.
package favoritesapi

import (
	"time"

	"gitdaily/api/internal/shared/github"
)

type StarredRepository struct {
	Repository github.Repository
	StarredAt  time.Time
}

type PermissionError struct{}

func (PermissionError) Error() string { return "GitHub Star permission denied" }

type AuthorizationError struct{}

func (AuthorizationError) Error() string { return "GitHub Star authorization rejected" }
