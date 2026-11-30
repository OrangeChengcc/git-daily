package application

import (
	identityapi "gitdaily/api/internal/contexts/auth/contracts"
)

var ErrNotFound = identityapi.ErrNotFound
var ErrGitHubReauthorizationRequired = identityapi.ErrGitHubReauthorizationRequired

// LoginError is a safe business failure category mapped to a redirect by the handler.
type LoginError struct{ Reason string }

func (e *LoginError) Error() string { return "login failed: " + e.Reason }
