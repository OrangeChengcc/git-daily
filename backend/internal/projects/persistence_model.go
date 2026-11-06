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
	ProjectID        string             `gorm:"column:project_id;primaryKey"`
	Description      string             `gorm:"column:description"`
	GeneratedAt      pgtype.Timestamptz `gorm:"column:generated_at;type:timestamptz"`
	GeneratorVersion pgtype.Text        `gorm:"column:generator_version;type:text"`
	// SHA-256 of the input used to generate the introduction; NULL for legacy curated content
	SourceHash pgtype.Text        `gorm:"column:source_hash;type:text"`
	UpdatedAt  pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
}

func (projectEnrichmentRow) TableName() string { return "project_enrichments" }

type projectStarHistoryRow struct {
	// Stable application project identifier
	ProjectID string `gorm:"column:project_id;primaryKey"`
	// API week value, preserved as a Unix timestamp in seconds; provider day boundaries are not guaranteed to align with UTC
	WeekStart int64 `gorm:"column:week_start;primaryKey"`
	// API total value: stars created during this week, not cumulative repository stars
	WeeklyTotal int64 `gorm:"column:weekly_total"`
	// API days array: seven nonnegative counts from Sunday through Saturday
	DailyCounts pq.Int64Array `gorm:"column:daily_counts;type:bigint[]"`
	// Time this weekly record was last fetched successfully; refresh by replacement, not addition
	FetchedAt pgtype.Timestamptz `gorm:"column:fetched_at;type:timestamptz"`
}

func (projectStarHistoryRow) TableName() string { return "project_star_history" }

type projectSyncStateRow struct {
	ProjectID       string             `gorm:"column:project_id;primaryKey"`
	NextCheckAt     pgtype.Timestamptz `gorm:"column:next_check_at;type:timestamptz"`
	LastCheckedAt   pgtype.Timestamptz `gorm:"column:last_checked_at;type:timestamptz"`
	LastAttemptedAt pgtype.Timestamptz `gorm:"column:last_attempted_at;type:timestamptz"`
	FailureCount    int32              `gorm:"column:failure_count"`
}

func (projectSyncStateRow) TableName() string { return "project_sync_state" }

type projectTrendingStatRow struct {
	// Stable application project identifier
	ProjectID string `gorm:"column:project_id;primaryKey"`
	// Stars created in the latest provider calendar day; NULL means unavailable, zero means confirmed no growth
	StarsToday pgtype.Int8 `gorm:"column:stars_today;type:bigint"`
	// Stars created across the latest seven provider calendar days, including the current day
	Stars7d pgtype.Int8 `gorm:"column:stars_7d;type:bigint"`
	// Stars created across the latest thirty provider calendar days, including the current day
	Stars30d pgtype.Int8 `gorm:"column:stars_30d;type:bigint"`
	// Last successful calculation time; NULL before the first successful calculation
	CalculatedAt pgtype.Timestamptz `gorm:"column:calculated_at;type:timestamptz"`
	// Most recent star-history synchronization attempt time
	SyncAttemptedAt pgtype.Timestamptz `gorm:"column:sync_attempted_at;type:timestamptz"`
	// Whether the most recent attempt failed; failures must preserve previously successful totals
	SyncFailed bool `gorm:"column:sync_failed"`
}

func (projectTrendingStatRow) TableName() string { return "project_trending_stats" }

type top100EntryRow struct {
	SnapshotID int64 `gorm:"column:snapshot_id;primaryKey"`
	// Position in this snapshot, 1 through 100; metadata or Star updates do not change the rank
	Rank int16 `gorm:"column:rank;primaryKey"`
	// Stable projects.id; deletion is restricted to preserve ranking history
	ProjectID string `gorm:"column:project_id"`
}

func (top100EntryRow) TableName() string { return "top100_entries" }

type top100SnapshotRow struct {
	ID int64 `gorm:"column:id;primaryKey"`
	// Ranking provider or acquisition method; no project metadata is copied into the snapshot
	Source string `gorm:"column:source"`
	// Actual number of entries; the publisher validates count and contiguous ranks in the publishing transaction
	ProjectCount int16 `gorm:"column:project_count"`
	// Time this ranking was acquired from its source
	FetchedAt pgtype.Timestamptz `gorm:"column:fetched_at;type:timestamptz"`
	// NULL while unpublished; latest published_at, then id identifies the current board
	PublishedAt pgtype.Timestamptz `gorm:"column:published_at;type:timestamptz"`
}

func (top100SnapshotRow) TableName() string { return "top100_snapshots" }

type listStarSyncCandidatesRow struct {
	Catalog projectCatalogRow `gorm:"embedded"`
}

type listTrendingProjectsRow struct {
	Catalog   projectCatalogRow      `gorm:"embedded"`
	Stats     projectTrendingStatRow `gorm:"embedded;embeddedPrefix:stats_"`
	WeekStart int64                  `gorm:"column:week_start"`
}

type saveStarWeekParams struct {
	ProjectID   string
	WeekStart   int64
	WeeklyTotal int64
	DailyCounts []int64
	FetchedAt   pgtype.Timestamptz
}

type saveTrendingStatsParams struct {
	ProjectID    string
	StarsToday   pgtype.Int8
	Stars7d      pgtype.Int8
	Stars30d     pgtype.Int8
	CalculatedAt pgtype.Timestamptz
}

type createTop100SnapshotParams struct {
	Source       string
	ProjectCount int16
	FetchedAt    pgtype.Timestamptz
}

type insertTop100EntryParams struct {
	SnapshotID int64
	Rank       int16
	GithubID   pgtype.Int8
}

type listTop100EntriesParams struct {
	SnapshotID int64
	Offset     int32
}

type listTop100EntriesRow struct {
	Rank    int16             `gorm:"column:rank"`
	Catalog projectCatalogRow `gorm:"embedded"`
}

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
