package application

import (
	"fmt"
)

// Only fixed stages, whitelisted reasons and numeric statuses may reach logs.
// Never retain the upstream error, URL, response body, code, or token here.
type OAuthFailure struct {
	Stage  string
	Reason string
	Status int
}

func (e *OAuthFailure) Error() string {
	return fmt.Sprintf("GitHub authentication failed: stage=%s reason=%s status=%d", e.Stage, e.Reason, e.Status)
}
