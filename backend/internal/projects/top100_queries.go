package projects

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm/clause"
)

func (q *queries) CreateTop100Snapshot(ctx context.Context, arg createTop100SnapshotParams) (int64, error) {
	row := top100SnapshotRow{Source: arg.Source, ProjectCount: arg.ProjectCount, FetchedAt: arg.FetchedAt}
	err := q.db.WithContext(ctx).Select("Source", "ProjectCount", "FetchedAt").Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).Create(&row).Error
	return row.ID, err
}

const existingTop100GitHubIDs = `SELECT github_id FROM projects
WHERE github_id = ANY((@p1)::bigint[]) AND synced_at IS NOT NULL AND stars IS NOT NULL
`

func (q *queries) ExistingTop100GitHubIDs(ctx context.Context, dollar_1 []int64) ([]pgtype.Int8, error) {
	var rows []projectRow
	err := q.db.WithContext(ctx).Select("github_id").Where("github_id IN ? AND synced_at IS NOT NULL AND stars IS NOT NULL", dollar_1).Find(&rows).Error
	items := make([]pgtype.Int8, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.GithubID)
	}
	return items, err
}

const insertTop100Entry = `INSERT INTO top100_entries (snapshot_id, rank, project_id)
SELECT (@p1), (@p2), p.id
FROM projects p WHERE p.github_id = (@p3)
RETURNING project_id
`

func (q *queries) InsertTop100Entry(ctx context.Context, arg insertTop100EntryParams) (string, error) {
	row := q.db.WithContext(ctx).Raw(insertTop100Entry, sql.Named("p1", arg.SnapshotID), sql.Named("p2", arg.Rank), sql.Named("p3", arg.GithubID)).Row()
	var project_id string
	err := row.Scan(&project_id)
	return project_id, err
}

func (q *queries) LatestTop100Snapshot(ctx context.Context) (top100SnapshotRow, error) {
	var row top100SnapshotRow
	err := q.db.WithContext(ctx).Where("published_at IS NOT NULL").Order("published_at DESC").Order("id DESC").Take(&row).Error
	return row, rowError(err)
}

const listTop100Entries = `WITH page_entries AS MATERIALIZED (
    SELECT rank, project_id FROM top100_entries
    WHERE snapshot_id = (@p1)
    ORDER BY rank
    LIMIT 20 OFFSET (@p2)
)
SELECT e.rank, p.id, p.github_id, p.github_name, p.github_full_name, p.owner_login, p.owner_avatar_url, p.github_description, p.language, p.topics, p.license, p.stars, p.forks, p.subscribers_count, p.open_issues, p.default_branch, p.visibility, p.archived, p.disabled, p.is_fork, p.is_template, p.html_url, p.homepage, p.clone_url, p.ssh_url, p.github_created_at, p.github_updated_at, p.pushed_at, p.synced_at, p.sync_attempted_at, p.sync_failed, p.description
FROM page_entries e
JOIN project_catalog p ON p.id = e.project_id
ORDER BY e.rank
`

func (q *queries) ListTop100Entries(ctx context.Context, arg listTop100EntriesParams) ([]listTop100EntriesRow, error) {
	var items []listTop100EntriesRow
	result := q.db.WithContext(ctx).Raw(listTop100Entries, sql.Named("p1", arg.SnapshotID), sql.Named("p2", arg.Offset)).Scan(&items)
	return items, result.Error
}

const publishTop100Snapshot = `UPDATE top100_snapshots s SET published_at = now()
WHERE s.id = (@p1) AND s.published_at IS NULL AND s.project_count = 100
    AND (SELECT count(*) FROM top100_entries e WHERE e.snapshot_id = s.id) = s.project_count
    AND (SELECT min(rank) FROM top100_entries e WHERE e.snapshot_id = s.id) = 1
    AND (SELECT max(rank) FROM top100_entries e WHERE e.snapshot_id = s.id) = s.project_count
`

func (q *queries) PublishTop100Snapshot(ctx context.Context, id int64) (int64, error) {
	result := q.db.WithContext(ctx).Exec(publishTop100Snapshot, sql.Named("p1", id))
	return result.RowsAffected, result.Error
}
