package auth

import "errors"

var ErrNotFound = errors.New("authentication record not found")
var ErrGitHubReauthorizationRequired = errors.New("GitHub refresh authorization is no longer valid")

// LoginError is a safe business failure category mapped to a redirect by the handler.
type LoginError struct{ Reason string }

func (e *LoginError) Error() string { return "login failed: " + e.Reason }
