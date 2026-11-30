package application

import "errors"

var ErrProjectNotFound = errors.New("favorite project not found")
var ErrGitHubNotConnected = errors.New("GitHub account is not connected")
var ErrSyncNotConfigured = errors.New("GitHub synchronization is not configured")
