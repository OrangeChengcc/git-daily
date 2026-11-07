package projects

import "context"

// Resolve complete metadata by numeric GitHub identity, preserving stable app IDs.
func (r *Repository) ExistingTop100Projects(ctx context.Context, ids []int64) (map[int64]string, error) {
	var rows []projectRow
	if err := r.database.WithContext(ctx).Select("id", "github_id").Where("github_id IN ? AND synced_at IS NOT NULL AND stars IS NOT NULL", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	existing := make(map[int64]string, len(rows))
	for _, row := range rows {
		existing[row.GithubID.Int64] = row.ID
	}
	return existing, nil
}

func (r *Repository) ProjectRecordsByIDs(ctx context.Context, ids []string) ([]ProjectRecord, error) {
	var rows []projectCatalogRow
	if err := r.database.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	records := make([]ProjectRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, ProjectRecord{Project: projectFromRow(row), SyncFailed: row.SyncFailed})
	}
	return records, nil
}

func (r *Repository) TryTop100SyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203504)
}
