package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	projecttasksdb "gitdaily/api/internal/process/projecttasks/adapters/postgres"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"

	application "gitdaily/api/internal/contexts/content/description/application"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Repository struct{ database *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{database: db} }
func (r *Repository) Release(ctx context.Context, claims []projecttasksapp.Claim) error {
	return projecttasksdb.NewRepository(r.database).Release(ctx, claims)
}

type descriptionInput struct {
	Name              string   `json:"name"`
	GitHubDescription string   `json:"github_description"`
	Topics            []string `json:"topics"`
}

func DescriptionInputHash(name, githubDescription string, topics []string) string {
	data, _ := json.Marshal(descriptionInput{Name: name, GitHubDescription: githubDescription, Topics: topics})
	return stringHash(data)
}

func stringHash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// ReconcileDescriptionInputs seeds hashes for existing projects and requests a
// refresh only when the current name/description/topics input changed.
func (r *Repository) ReconcileDescriptionInputs(ctx context.Context) error {
	var rows []descriptionJobRow
	if err := r.database.WithContext(ctx).Raw(`SELECT p.id AS project_id,
 COALESCE(p.github_name,'') AS name,COALESCE(p.github_description,'') AS github_description,
 COALESCE(p.topics,'{}') AS topics,COALESCE(p.description,'') AS description,
 p.synced_at,t.input_hash
 FROM projects p JOIN project_tasks t ON t.project_id=p.id AND t.task_type='description'
 WHERE p.visibility='public' ORDER BY p.id`).Scan(&rows).Error; err != nil {
		return err
	}
	tasks := projecttasksdb.NewRepository(r.database)
	for _, row := range rows {
		hash := DescriptionInputHash(row.Name, row.GitHubDescription, row.Topics)
		if row.InputHash == "" {
			// The first scan establishes a baseline. Existing nonempty text is
			// preserved and is not regenerated merely because 00036 was deployed.
			if err := r.database.WithContext(ctx).Exec(`UPDATE project_tasks SET input_hash=?,updated_at=now() WHERE project_id=? AND task_type='description' AND input_hash IS NULL`, hash, row.ProjectID).Error; err != nil {
				return err
			}
			if strings.TrimSpace(row.Description) == "" && row.SyncedAt.Valid && row.InputHash == "" {
				if err := tasks.Request(ctx, row.ProjectID, projecttasksapp.Description); err != nil {
					return err
				}
			}
			continue
		}
		if row.InputHash == hash {
			continue
		}
		if err := r.database.WithContext(ctx).Exec(`UPDATE project_tasks SET input_hash=?,updated_at=now() WHERE project_id=? AND task_type='description'`, hash, row.ProjectID).Error; err != nil {
			return err
		}
		if err := tasks.RequestRefresh(ctx, row.ProjectID, projecttasksapp.Description); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) ClaimDescriptionJobs(ctx context.Context, size int32) ([]application.DescriptionJob, error) {
	claims, err := projecttasksdb.NewRepository(r.database).Claim(ctx, projecttasksapp.Description, time.Now(), size, false)
	if err != nil {
		return nil, err
	}
	var rows []descriptionJobRow
	if err := r.database.WithContext(ctx).Raw(`SELECT id AS project_id,COALESCE(github_name,'') AS name,
 COALESCE(github_description,'') AS github_description,COALESCE(topics,'{}') AS topics FROM projects WHERE visibility='public' AND id IN ?`, descriptionClaimIDs(claims)).Scan(&rows).Error; err != nil {
		return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, err)
	}
	byID := make(map[string]descriptionJobRow, len(rows))
	for _, row := range rows {
		byID[row.ProjectID] = row
	}
	out := make([]application.DescriptionJob, 0, len(claims))
	for _, c := range claims {
		row, ok := byID[c.ProjectID]
		if !ok {
			return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, fmt.Errorf("project %s not found", c.ProjectID))
		}
		out = append(out, application.DescriptionJob{Claim: c, ProjectID: c.ProjectID, Name: row.Name, GitHubDescription: row.GitHubDescription, Topics: append([]string{}, row.Topics...), Attempts: c.FailureCount + 1, InputHash: DescriptionInputHash(row.Name, row.GitHubDescription, row.Topics)})
	}
	return out, nil
}

func descriptionClaimIDs(claims []projecttasksapp.Claim) []string {
	ids := make([]string, len(claims))
	for i, c := range claims {
		ids[i] = c.ProjectID
	}
	return ids
}

func (r *Repository) MarkDescriptionReady(ctx context.Context, job application.DescriptionJob, value string) (bool, error) {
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
	tasks := projecttasksdb.NewRepository(tx)
	owned, err := tasks.Lock(ctx, job.Claim)
	if err != nil || !owned {
		return false, err
	}
	current, err := tasks.IsCurrent(ctx, job.Claim)
	if err != nil {
		return false, err
	}
	if !current {
		if err := tasks.Complete(ctx, job.Claim, projecttasksapp.Completion{Result: "superseded"}); err != nil {
			return false, err
		}
		return false, tx.Commit().Error
	}
	var row descriptionJobRow
	if err := tx.Raw(`SELECT COALESCE(p.github_name,'') AS name,
 COALESCE(p.github_description,'') AS github_description,
 COALESCE(p.topics,'{}') AS topics,COALESCE(p.description,'') AS description,
 p.synced_at,t.input_hash
 FROM projects p JOIN project_tasks t ON t.project_id=p.id AND t.task_type='description'
 WHERE p.id=?`, job.ProjectID).Scan(&row).Error; err != nil {
		return false, err
	}
	currentHash := DescriptionInputHash(row.Name, row.GitHubDescription, row.Topics)
	if currentHash != job.InputHash {
		if err := tx.Exec(`UPDATE project_tasks SET input_hash=?,updated_at=now() WHERE project_id=? AND task_type='description'`, currentHash, job.ProjectID).Error; err != nil {
			return false, err
		}
		if err := projecttasksdb.NewRepository(tx).RequestRefresh(ctx, job.ProjectID, projecttasksapp.Description); err != nil {
			return false, err
		}
		if err := tasks.Complete(ctx, job.Claim, projecttasksapp.Completion{Result: "superseded"}); err != nil {
			return false, err
		}
		return false, tx.Commit().Error
	}
	hash := job.InputHash
	if err := tasks.Complete(ctx, job.Claim, projecttasksapp.Completion{Result: "ready", InputHash: &hash}); err != nil {
		return false, err
	}
	result := tx.Table("projects").Where("id=? AND btrim(description)=''", job.ProjectID).Update("description", value)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, tx.Commit().Error
}
func (r *Repository) MarkDescriptionFailed(ctx context.Context, job application.DescriptionJob, delay time.Duration, reason string) error {
	return projecttasksdb.NewRepository(r.database).Fail(ctx, job.Claim, time.Now().Add(delay), reason)
}
func (r *Repository) MarkDescriptionSkipped(ctx context.Context, job application.DescriptionJob, reason string) error {
	return projecttasksdb.NewRepository(r.database).Complete(ctx, job.Claim, projecttasksapp.Completion{Status: "skipped", Result: reason})
}

var _ application.DescriptionStore = (*Repository)(nil)
