// Package identityapi exposes the current user and account connection errors.
package identityapi

import (
	"errors"
	"time"
)

var (
	ErrNotFound     = errors.New("authentication record not found")
	ErrNotConnected = errors.New("GitHub account is not connected")
)

type User struct {
	ID                 string
	RegistrationNumber int64
	GitHubID           int64
	GitHubLogin        string
	DisplayName        *string
	AvatarURL          *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	LastLoginAt        time.Time
}
