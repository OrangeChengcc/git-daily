package projects

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lib/pq"
)

type projectRow struct {
	// Stable application identifier; kept unchanged for existing local bookmarks
	ID string `gorm:"column:id;primaryKey"`
	// GitHub repository numeric identifier
	GithubID pgtype.Int8 `gorm:"column:github_id;type:bigint"`
	// GitHub repository name, also used for display; replaces curated name
	GithubName pgtype.Text `gorm:"column:github_name;type:text"`
	// Latest owner/repository path returned by GitHub
	GithubFullName pgtype.Text `gorm:"column:github_full_name;type:text"`
	// GitHub owner.login
	OwnerLogin pgtype.Text `gorm:"column:owner_login;type:text"`
	// GitHub owner.avatar_url
	OwnerAvatarUrl pgtype.Text `gorm:"column:owner_avatar_url;type:text"`
	// Original GitHub repository description
	GithubDescription pgtype.Text    `gorm:"column:github_description;type:text"`
	Language          pgtype.Text    `gorm:"column:language;type:text"`
	Topics            pq.StringArray `gorm:"column:topics;type:text[]"`
	// GitHub license SPDX identifier, falling back to license name
	License          pgtype.Text        `gorm:"column:license;type:text"`
	Stars            pgtype.Int8        `gorm:"column:stars;type:bigint"`
	Forks            pgtype.Int8        `gorm:"column:forks;type:bigint"`
	SubscribersCount pgtype.Int8        `gorm:"column:subscribers_count;type:bigint"`
	OpenIssues       pgtype.Int8        `gorm:"column:open_issues;type:bigint"`
	DefaultBranch    pgtype.Text        `gorm:"column:default_branch;type:text"`
	Visibility       pgtype.Text        `gorm:"column:visibility;type:text"`
	Archived         bool               `gorm:"column:archived"`
	Disabled         bool               `gorm:"column:disabled"`
	IsFork           bool               `gorm:"column:is_fork"`
	IsTemplate       bool               `gorm:"column:is_template"`
	HtmlUrl          pgtype.Text        `gorm:"column:html_url;type:text"`
	Homepage         pgtype.Text        `gorm:"column:homepage;type:text"`
	CloneUrl         pgtype.Text        `gorm:"column:clone_url;type:text"`
	SshUrl           pgtype.Text        `gorm:"column:ssh_url;type:text"`
	GithubCreatedAt  pgtype.Timestamptz `gorm:"column:github_created_at;type:timestamptz"`
	GithubUpdatedAt  pgtype.Timestamptz `gorm:"column:github_updated_at;type:timestamptz"`
	PushedAt         pgtype.Timestamptz `gorm:"column:pushed_at;type:timestamptz"`
	SyncedAt         pgtype.Timestamptz `gorm:"column:synced_at;type:timestamptz"`
	SyncAttemptedAt  pgtype.Timestamptz `gorm:"column:sync_attempted_at;type:timestamptz"`
	SyncFailed       bool               `gorm:"column:sync_failed"`
}

func (projectRow) TableName() string { return "projects" }

type projectCatalogRow struct {
	ID                string             `gorm:"column:id"`
	GithubID          pgtype.Int8        `gorm:"column:github_id;type:bigint"`
	GithubName        pgtype.Text        `gorm:"column:github_name;type:text"`
	GithubFullName    pgtype.Text        `gorm:"column:github_full_name;type:text"`
	OwnerLogin        pgtype.Text        `gorm:"column:owner_login;type:text"`
	OwnerAvatarUrl    pgtype.Text        `gorm:"column:owner_avatar_url;type:text"`
	GithubDescription pgtype.Text        `gorm:"column:github_description;type:text"`
	Language          pgtype.Text        `gorm:"column:language;type:text"`
	Topics            pq.StringArray     `gorm:"column:topics;type:text[]"`
	License           pgtype.Text        `gorm:"column:license;type:text"`
	Stars             pgtype.Int8        `gorm:"column:stars;type:bigint"`
	Forks             pgtype.Int8        `gorm:"column:forks;type:bigint"`
	SubscribersCount  pgtype.Int8        `gorm:"column:subscribers_count;type:bigint"`
	OpenIssues        pgtype.Int8        `gorm:"column:open_issues;type:bigint"`
	DefaultBranch     pgtype.Text        `gorm:"column:default_branch;type:text"`
	Visibility        pgtype.Text        `gorm:"column:visibility;type:text"`
	Archived          bool               `gorm:"column:archived"`
	Disabled          bool               `gorm:"column:disabled"`
	IsFork            bool               `gorm:"column:is_fork"`
	IsTemplate        bool               `gorm:"column:is_template"`
	HtmlUrl           pgtype.Text        `gorm:"column:html_url;type:text"`
	Homepage          pgtype.Text        `gorm:"column:homepage;type:text"`
	CloneUrl          pgtype.Text        `gorm:"column:clone_url;type:text"`
	SshUrl            pgtype.Text        `gorm:"column:ssh_url;type:text"`
	GithubCreatedAt   pgtype.Timestamptz `gorm:"column:github_created_at;type:timestamptz"`
	GithubUpdatedAt   pgtype.Timestamptz `gorm:"column:github_updated_at;type:timestamptz"`
	PushedAt          pgtype.Timestamptz `gorm:"column:pushed_at;type:timestamptz"`
	SyncedAt          pgtype.Timestamptz `gorm:"column:synced_at;type:timestamptz"`
	SyncAttemptedAt   pgtype.Timestamptz `gorm:"column:sync_attempted_at;type:timestamptz"`
	SyncFailed        bool               `gorm:"column:sync_failed"`
	Description       string             `gorm:"column:description"`
}

func (projectCatalogRow) TableName() string { return "project_catalog" }

type projectEnrichmentRow struct {
	ProjectID   string             `gorm:"column:project_id;primaryKey"`
	Description string             `gorm:"column:description"`
	Status      string             `gorm:"column:status"`
	Attempts    int32              `gorm:"column:attempts"`
	AvailableAt pgtype.Timestamptz `gorm:"column:available_at;type:timestamptz"`
	LockedAt    pgtype.Timestamptz `gorm:"column:locked_at;type:timestamptz"`
	LastError   pgtype.Text        `gorm:"column:last_error;type:text"`
	CreatedAt   pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	UpdatedAt   pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
}

func (projectEnrichmentRow) TableName() string { return "project_enrichments" }

type descriptionJobRow struct {
	ProjectID         string         `gorm:"column:project_id"`
	Name              string         `gorm:"column:name"`
	GitHubDescription string         `gorm:"column:github_description"`
	Topics            pq.StringArray `gorm:"column:topics;type:text[]"`
	Attempts          int32          `gorm:"column:attempts"`
}

type projectSyncStateRow struct {
	ProjectID       string             `gorm:"column:project_id;primaryKey"`
	NextCheckAt     pgtype.Timestamptz `gorm:"column:next_check_at;type:timestamptz"`
	LastCheckedAt   pgtype.Timestamptz `gorm:"column:last_checked_at;type:timestamptz"`
	LastAttemptedAt pgtype.Timestamptz `gorm:"column:last_attempted_at;type:timestamptz"`
	FailureCount    int32              `gorm:"column:failure_count"`
}

func (projectSyncStateRow) TableName() string { return "project_sync_state" }

type completeProjectCheckParams struct {
	CheckedAt   pgtype.Timestamptz
	NextCheckAt pgtype.Timestamptz
	ProjectID   string
}

type failProjectCheckParams struct {
	CheckedAt   pgtype.Timestamptz
	NextCheckAt pgtype.Timestamptz
	ProjectID   string
}

type findProjectForImportParams struct {
	GithubID       int64
	RepositoryPath string
}

type findProjectForImportRow struct {
	ID       string      `gorm:"column:id"`
	GithubID pgtype.Int8 `gorm:"column:github_id;type:bigint"`
}

type getReusableProjectByPathParams struct {
	Repository string
	DueAt      pgtype.Timestamptz
}

type insertImportedProjectParams struct {
	ID         string
	GithubID   pgtype.Int8
	GithubName pgtype.Text
}

type listProjectSyncCandidatesParams struct {
	DueAt     pgtype.Timestamptz
	BatchSize int32
}

type listProjectSyncCandidatesRow struct {
	ID           string      `gorm:"column:id"`
	GithubID     pgtype.Int8 `gorm:"column:github_id;type:bigint"`
	Repository   string      `gorm:"column:repository"`
	FailureCount int32       `gorm:"column:failure_count"`
}

type saveGitHubMetadataParams struct {
	GithubID          pgtype.Int8
	GithubDescription pgtype.Text
	Language          pgtype.Text
	Stars             pgtype.Int8
	Forks             pgtype.Int8
	GithubCreatedAt   pgtype.Timestamptz
	GithubUpdatedAt   pgtype.Timestamptz
	PushedAt          pgtype.Timestamptz
	OpenIssues        pgtype.Int8
	DefaultBranch     pgtype.Text
	Topics            pq.StringArray
	Homepage          pgtype.Text
	Archived          bool
	GithubName        pgtype.Text
	GithubFullName    pgtype.Text
	HtmlUrl           pgtype.Text
	SubscribersCount  pgtype.Int8
	Disabled          bool
	Visibility        pgtype.Text
	IsFork            bool
	IsTemplate        bool
	CloneUrl          pgtype.Text
	SshUrl            pgtype.Text
	OwnerLogin        pgtype.Text
	OwnerAvatarUrl    pgtype.Text
	License           pgtype.Text
	ID                string
}
