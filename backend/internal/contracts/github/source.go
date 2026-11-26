// Package github defines the data and outcomes returned by the GitHub source ports.
package github

import (
	"errors"
	"time"
)

type Owner struct {
	Login     string
	AvatarURL string
}

type License struct {
	SPDXID string
	Name   string
}

type Repository struct {
	Owner            *Owner
	License          *License
	ID               int64
	Name             string
	FullName         string
	HTMLURL          string
	Description      *string
	Language         *string
	Stars            *int64
	Forks            *int64
	SubscribersCount *int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	PushedAt         time.Time
	OpenIssues       int64
	DefaultBranch    string
	Topics           []string
	Homepage         *string
	Archived         bool
	Disabled         bool
	Visibility       string
	Fork             bool
	IsTemplate       bool
	CloneURL         string
	SSHURL           string
}

type SearchResult struct {
	TotalCount int
	Incomplete bool
	Items      []Repository
}

type README struct {
	Name        string
	Path        string
	SHA         string // README blob SHA
	CommitSHA   string // Repository commit used to resolve relative files
	Content     string
	Encoding    string
	HTMLURL     string
	DownloadURL string
}

type RateLimitError struct {
	RetryAt time.Time
}

func (e *RateLimitError) Error() string {
	return "GitHub API rate limit reached"
}

type StarredRepository struct {
	Repository Repository
	StarredAt  time.Time
}

type PermissionError struct{}

func (PermissionError) Error() string { return "GitHub Star permission denied" }

type AuthorizationError struct{}

func (AuthorizationError) Error() string { return "GitHub Star authorization rejected" }

type TrendingEntry struct {
	Repository string
	Growth     int64
}

var ErrNoREADME = errors.New("repository has no README")
