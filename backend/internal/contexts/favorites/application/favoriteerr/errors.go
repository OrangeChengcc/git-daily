package favoriteerr

import "errors"

var (
	ErrProjectNotFound    = errors.New("favorite project not found")
	ErrGitHubNotConnected = errors.New("GitHub account is not connected")
	ErrSyncNotConfigured  = errors.New("GitHub synchronization is not configured")
)
