package description

import (
	"context"
	"time"

	"gitdaily/api/internal/projecttasks"
	"gorm.io/gorm"
)

type Repository struct{ database *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{database: db} }
func (r *Repository) Release(ctx context.Context, claims []projecttasks.Claim) error {
	return projecttasks.NewRepository(r.database).Release(ctx, claims)
}

func (r *Repository) ClaimDescriptionJobs(ctx context.Context, size int32) ([]DescriptionJob, error) {
	claims, err := projecttasks.NewRepository(r.database).Claim(ctx, projecttasks.Description, time.Now(), size, false)
	if err != nil {
		return nil, err
	}
	out := make([]DescriptionJob, 0, len(claims))
	for _, c := range claims {
		var row descriptionJobRow
		if err := r.database.WithContext(ctx).Raw(`SELECT id AS project_id,COALESCE(github_name,'') AS name,
 COALESCE(github_description,'') AS github_description,COALESCE(topics,'{}') AS topics FROM projects WHERE id=?`, c.ProjectID).Scan(&row).Error; err != nil {
			return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
		}
		out = append(out, DescriptionJob{Claim: c, ProjectID: c.ProjectID, Name: row.Name, GitHubDescription: row.GitHubDescription, Topics: append([]string{}, row.Topics...), Attempts: c.FailureCount + 1})
	}
	return out, nil
}

func (r *Repository) MarkDescriptionReady(ctx context.Context, job DescriptionJob, value string) (bool, error) {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return false, tx.Error
	}
	defer tx.Rollback()
	// Take the project row before its task, matching metadata/manual writes.
	// Concurrent input changes must commit their request before we validate it.
	var id string
	if err := tx.Raw("SELECT id FROM projects WHERE id=? FOR UPDATE", job.ProjectID).Row().Scan(&id); err != nil {
		return false, err
	}
	tasks := projecttasks.NewRepository(tx)
	owned, err := tasks.Lock(ctx, job.Claim)
	if err != nil || !owned {
		return false, err
	}
	current, err := tasks.IsCurrent(ctx, job.Claim)
	if err != nil {
		return false, err
	}
	if !current {
		if err := tasks.Complete(ctx, job.Claim, projecttasks.Completion{Result: "superseded"}); err != nil {
			return false, err
		}
		return false, tx.Commit().Error
	}
	result := tx.Table("projects").Where("id=? AND btrim(description)=''", job.ProjectID).Update("description", value)
	if result.Error != nil {
		return false, result.Error
	}
	if err := tasks.Complete(ctx, job.Claim, projecttasks.Completion{Result: "ready"}); err != nil {
		return false, err
	}
	return result.RowsAffected > 0, tx.Commit().Error
}
func (r *Repository) MarkDescriptionFailed(ctx context.Context, job DescriptionJob, delay time.Duration, reason string) error {
	return projecttasks.NewRepository(r.database).Fail(ctx, job.Claim, time.Now().Add(delay), reason)
}
func (r *Repository) MarkDescriptionSkipped(ctx context.Context, job DescriptionJob, reason string) error {
	return projecttasks.NewRepository(r.database).Complete(ctx, job.Claim, projecttasks.Completion{Status: "skipped", Result: reason})
}

var _ DescriptionStore = (*Repository)(nil)
