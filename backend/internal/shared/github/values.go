package github

import "regexp"

// repositoryPath is the owner/repository wire format. Every entry point that
// accepts a repository path shares this definition so validation cannot drift.
var repositoryPath = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// RepositoryRef is a GitHub owner/repository path. GitHub paths are
// case-insensitive for identity but keep their original case for display.
type RepositoryRef string

func (r RepositoryRef) Valid() bool { return repositoryPath.MatchString(string(r)) }

// Visibility is the GitHub repository visibility vocabulary. Only public
// repositories may enter the public catalog; unknown values fail closed.
type Visibility string

const (
	Public   Visibility = "public"
	Private  Visibility = "private"
	Internal Visibility = "internal"
)

func (v Visibility) IsPublic() bool { return v == Public }

// RevokesPublicAccess reports whether the value proves the repository is no
// longer public. Unknown values must never revoke existing catalog access.
func (v Visibility) RevokesPublicAccess() bool { return v == Private || v == Internal }

func (v Visibility) Valid() bool { return v.IsPublic() || v.RevokesPublicAccess() }
