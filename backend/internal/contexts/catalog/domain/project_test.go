package domain

import (
	"testing"

	"gitdaily/api/internal/shared/github"
)

func TestMetadataUpdateApply(t *testing.T) {
	subscribers := int64(3)
	for _, test := range []struct {
		name   string
		update MetadataUpdate
		want   StateChange
	}{
		{"private star payload revokes", MetadataUpdate{Visibility: github.Private, SubscribersCount: &subscribers}, StateChange{RevokePublicAccess: true}},
		{"internal sparse payload revokes", MetadataUpdate{Visibility: github.Internal}, StateChange{RevokePublicAccess: true}},
		{"unknown visibility never revokes", MetadataUpdate{Visibility: "", SubscribersCount: &subscribers}, StateChange{SaveMetadata: true}},
		{"public preview for new project", MetadataUpdate{Visibility: github.Public}, StateChange{SavePreview: true}},
		{"public preview keeps completed metadata", MetadataUpdate{Visibility: github.Public, Synced: true}, StateChange{}},
		{"complete payload saves metadata", MetadataUpdate{Visibility: github.Public, SubscribersCount: &subscribers, Synced: true}, StateChange{SaveMetadata: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.update.Apply(); got != test.want {
				t.Fatalf("Apply() = %+v, want %+v", got, test.want)
			}
		})
	}
}
