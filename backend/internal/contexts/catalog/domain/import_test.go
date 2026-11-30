package domain

import (
	"errors"
	"testing"
)

func TestResolveImportID(t *testing.T) {
	id, different := int64(42), int64(43)
	for _, test := range []struct {
		name, visibility, existingID string
		existingGitHubID             *int64
		want                         string
		err                          error
	}{
		{name: "new public repository", visibility: "public", want: "owner/current"},
		{name: "new private repository", visibility: "private", err: ErrPrivateImport},
		{name: "existing repository changed visibility", visibility: "private", existingID: "owner/old", existingGitHubID: &id, want: "owner/old"},
		{name: "legacy seed without GitHub ID", visibility: "public", existingID: "owner/old", want: "owner/old"},
		{name: "path taken by a different repository", visibility: "public", existingID: "owner/old", existingGitHubID: &different, err: ErrRepositoryConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := ImportCandidate{GitHubID: id, FullName: "owner/current", Visibility: test.visibility}
			got, err := candidate.ResolveID(test.existingID, test.existingGitHubID)
			if got != test.want || !errors.Is(err, test.err) {
				t.Fatalf("ResolveID() = (%q, %v), want (%q, %v)", got, err, test.want, test.err)
			}
		})
	}
}
