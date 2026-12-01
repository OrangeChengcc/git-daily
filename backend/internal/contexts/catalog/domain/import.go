package domain

import (
	"errors"

	"gitdaily/api/internal/shared/github"
)

var (
	ErrIncompleteMetadata = errors.New("full repository metadata is required for import")
	ErrPrivateImport      = errors.New("only public repositories can be imported")
	ErrRepositoryConflict = errors.New("repository path belongs to a different GitHub ID")
)

// ImportCandidate contains the fields that govern admission to the Catalog.
type ImportCandidate struct {
	GitHubID    int64
	Name        string
	FullName    string
	Visibility  string
	Stars       *int64
	Forks       *int64
	Subscribers *int64
}

func (c ImportCandidate) ValidateMetadata() error {
	if c.GitHubID <= 0 || c.Name == "" || !github.RepositoryRef(c.FullName).Valid() || c.Stars == nil || c.Forks == nil || c.Subscribers == nil {
		return ErrIncompleteMetadata
	}
	return nil
}

// ResolveID preserves an existing Catalog ID even if the repository was renamed
// or its visibility changed. A new ID is issued only for a public repository.
func (c ImportCandidate) ResolveID(existingID string, existingGitHubID *int64) (string, error) {
	if existingID == "" {
		if !github.Visibility(c.Visibility).IsPublic() {
			return "", ErrPrivateImport
		}
		return c.FullName, nil
	}
	if existingGitHubID != nil && *existingGitHubID != c.GitHubID {
		return "", ErrRepositoryConflict
	}
	return existingID, nil
}
