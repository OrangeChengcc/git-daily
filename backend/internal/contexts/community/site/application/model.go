package application

import (
	"time"
)

type RepositorySnapshot struct {
	Repository  string
	HTMLURL     string
	Stars       int64
	UpdatedAt   time.Time
	Unavailable bool
}
