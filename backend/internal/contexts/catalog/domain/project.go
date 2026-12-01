package domain

import "gitdaily/api/internal/shared/github"

// MetadataUpdate is one GitHub metadata snapshot applied to a catalog project.
type MetadataUpdate struct {
	Visibility       github.Visibility
	SubscribersCount *int64
	Synced           bool
}

// Apply decides how a GitHub snapshot changes catalog state. A proven
// non-public payload revokes public access immediately, even when the rest of
// the payload is sparse; a public preview never overwrites completed metadata;
// only a complete public payload counts as a finished metadata check.
func (u MetadataUpdate) Apply() StateChange {
	if u.Visibility.RevokesPublicAccess() {
		return StateChange{RevokePublicAccess: true}
	}
	if u.SubscribersCount == nil {
		if u.Synced {
			return StateChange{}
		}
		return StateChange{SavePreview: true}
	}
	return StateChange{SaveMetadata: true}
}

type StateChange struct {
	RevokePublicAccess bool
	SavePreview        bool
	SaveMetadata       bool
}
