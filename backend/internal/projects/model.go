package projects

import "time"

type Owner struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatarUrl"`
}

type Project struct {
	Owner            *Owner   `json:"owner,omitempty"`
	License          *string  `json:"license,omitempty"`
	GitHubID         *int64   `json:"githubId,omitempty"`
	GitHubName       *string  `json:"githubName,omitempty"`
	FullName         *string  `json:"fullName,omitempty"`
	HTMLURL          *string  `json:"htmlUrl,omitempty"`
	SubscribersCount *int64   `json:"subscribersCount,omitempty"`
	Disabled         bool     `json:"disabled"`
	Visibility       *string  `json:"visibility,omitempty"`
	Fork             bool     `json:"fork"`
	IsTemplate       bool     `json:"isTemplate"`
	CloneURL         *string  `json:"cloneUrl,omitempty"`
	SSHURL           *string  `json:"sshUrl,omitempty"`
	ID               string   `json:"id"`
	Description      string   `json:"description"`
	Tags             []string `json:"tags"`
	// Category is a deprecated compatibility projection of the first tag.
	Category          string     `json:"category"`
	Language          string     `json:"language"`
	Stars             *int64     `json:"stars"`
	Forks             *int64     `json:"forks,omitempty"`
	GitHubDescription *string    `json:"githubDescription,omitempty"`
	CreatedAt         *time.Time `json:"createdAt,omitempty"`
	UpdatedAt         *time.Time `json:"updatedAt,omitempty"`
	PushedAt          *time.Time `json:"pushedAt,omitempty"`
	OpenIssues        *int64     `json:"openIssues,omitempty"`
	DefaultBranch     string     `json:"defaultBranch,omitempty"`
	Topics            []string   `json:"topics"`
	Homepage          *string    `json:"homepage,omitempty"`
	Archived          bool       `json:"archived"`
	DataAvailable     bool       `json:"dataAvailable"`
	SyncedAt          *time.Time `json:"syncedAt,omitempty"`
}

type ListResponse struct {
	Projects []Project `json:"projects"`
	Tags     []string  `json:"tags"`
	// Categories is a deprecated alias of Tags.
	Categories  []string `json:"categories"`
	Unavailable bool     `json:"unavailable"`
}

// ProjectRecord carries availability metadata alongside the public project model.
type ProjectRecord struct {
	Project    Project
	SyncFailed bool
}

type SyncCandidate struct {
	ID           string
	GitHubID     int64
	Repository   string
	FailureCount int32
}

type StarSyncCandidate struct {
	ID         string
	Repository string
	CreatedAt  time.Time
}
