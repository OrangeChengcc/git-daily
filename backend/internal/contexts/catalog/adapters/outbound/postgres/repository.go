package postgres

import (
	"context"
	"database/sql"
	"errors"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contexts/catalog/domain"
	"gitdaily/api/internal/platform/postgres"
	taskcontracts "gitdaily/api/internal/scheduling/projecttasks/contracts"
	"gitdaily/api/internal/shared/github"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
)

type Repository struct {
	database      *gorm.DB
	queries       *queries
	checkInterval time.Duration
	tasks         TaskStoreFactory
}

type TaskStoreFactory func(*gorm.DB) taskcontracts.Store

func NewRepository(database *gorm.DB, tasks TaskStoreFactory) *Repository {
	return &Repository{database: database, queries: newQueries(database), checkInterval: 24 * time.Hour, tasks: tasks}
}

func (r *Repository) ListProjects(ctx context.Context) ([]catalogapi.ProjectRecord, error) {
	rows, err := r.queries.ListProjects(ctx)
	items := make([]catalogapi.ProjectRecord, 0, len(rows))
	for _, v := range rows {
		items = append(items, catalogapi.ProjectRecord{Project: projectFromRow(v), SyncFailed: v.SyncFailed})
	}
	return items, err
}

// Revalidate cached membership against current visibility. A cache or database
// outage must never revive a project whose public access has been withdrawn.
func (r *Repository) PublicProjectIDs(ctx context.Context, ids []string) ([]string, error) {
	result := []string{}
	if len(ids) == 0 {
		return result, nil
	}
	err := r.database.WithContext(ctx).Model(&projectRow{}).Where("id IN ? AND visibility = 'public'", ids).Pluck("id", &result).Error
	return result, err
}

func (r *Repository) MarkSyncFailed(ctx context.Context, id string) error {
	_, err := r.RecordSyncFailure(ctx, id, time.Now(), time.Now().Add(time.Hour))
	return err
}

func (r *Repository) ConfigureCheckInterval(interval time.Duration) { r.checkInterval = interval }

func (r *Repository) Save(ctx context.Context, id string, repo github.Repository) error {
	tx := r.database.WithContext(ctx).Begin()
	if tx.Error != nil {
		return tx.Error
	}
	defer tx.Rollback()
	var synced pgtype.Timestamptz
	if err := tx.Raw("SELECT synced_at FROM projects WHERE id=? FOR UPDATE", id).Row().Scan(&synced); err != nil {
		return err
	}
	change := domain.MetadataUpdate{
		Visibility:       github.Visibility(repo.Visibility),
		SubscribersCount: repo.SubscribersCount,
		Synced:           synced.Valid,
	}.Apply()
	switch {
	case change.RevokePublicAccess:
		if err := tx.Table("projects").Where("id=?", id).Update("visibility", repo.Visibility).Error; err != nil {
			return err
		}
	case change.SavePreview:
		if _, err := r.queries.WithTx(tx).SaveGitHubMetadata(ctx, githubMetadataParams(id, repo)); err != nil {
			return err
		}
	case change.SaveMetadata:
		now := time.Now()
		if _, err := r.saveCheckedMetadata(ctx, r.queries.WithTx(tx), id, repo, now, now.Add(r.checkInterval)); err != nil {
			return err
		}
	}
	return tx.Commit().Error
}

func githubMetadataParams(id string, repo github.Repository) saveGitHubMetadataParams {
	var login, avatar *string
	if repo.Owner != nil {
		login, avatar = &repo.Owner.Login, &repo.Owner.AvatarURL
	}
	return saveGitHubMetadataParams{
		ID: id, GithubID: number(repo.ID), GithubDescription: text(repo.Description),
		Language: text(repo.Language), Stars: optionalNumber(repo.Stars), Forks: optionalNumber(repo.Forks),
		GithubCreatedAt: timestamp(repo.CreatedAt), GithubUpdatedAt: timestamp(repo.UpdatedAt),
		PushedAt: timestamp(repo.PushedAt), OpenIssues: number(repo.OpenIssues),
		DefaultBranch: text(&repo.DefaultBranch), Topics: repo.Topics, Homepage: text(repo.Homepage), Archived: repo.Archived,
		GithubName: text(&repo.Name), GithubFullName: text(&repo.FullName), HtmlUrl: text(&repo.HTMLURL),
		SubscribersCount: optionalNumber(repo.SubscribersCount), Disabled: repo.Disabled, Visibility: visibilityText(repo.Visibility),
		IsFork: repo.Fork, IsTemplate: repo.IsTemplate, CloneUrl: text(&repo.CloneURL), SshUrl: text(&repo.SSHURL),
		OwnerLogin: text(login), OwnerAvatarUrl: text(avatar), License: text(licenseLabel(repo.License)),
	}
}

func licenseLabel(license *github.License) *string {
	if license == nil {
		return nil
	}
	value := license.SPDXID
	if value == "" || value == "NOASSERTION" {
		value = license.Name
	}
	if value == "" {
		return nil
	}
	return &value
}

// The lock is held on a dedicated connection and scoped to the database schema.
// Instances using the same schema coordinate; isolated test schemas stay independent.
func (r *Repository) TrySyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203501)
}

func (r *Repository) trySyncLock(ctx context.Context, lockID int64) (func(), bool, error) {
	return postgres.TrySessionLock(ctx, r.database, int32(lockID))
}

func number(n int64) pgtype.Int8 { return pgtype.Int8{Int64: n, Valid: true} }
func optionalNumber(n *int64) pgtype.Int8 {
	if n == nil {
		return pgtype.Int8{}
	}
	return number(*n)
}

func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// visibilityText leaves unknown visibility NULL so SaveGitHubMetadata keeps the
// stored value instead of writing an unrecognized level that revokes access.
func visibilityText(v string) pgtype.Text {
	if !github.Visibility(v).Valid() {
		return pgtype.Text{}
	}
	return pgtype.Text{String: v, Valid: true}
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

func timePointer(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func intPointer(n pgtype.Int8) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func textPointer(s pgtype.Text) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func projectFromRow(row projectCatalogRow) catalogapi.Project {
	language := "未指定语言"
	if row.Language.Valid && row.Language.String != "" {
		language = row.Language.String
	}
	topics := row.Topics
	if topics == nil {
		topics = []string{}
	}
	p := catalogapi.Project{
		ID: row.ID, Description: row.Description,
		Language: language, Stars: intPointer(row.Stars), Forks: intPointer(row.Forks),
		GitHubDescription: textPointer(row.GithubDescription), License: textPointer(row.License),
		CreatedAt: timePointer(row.GithubCreatedAt), UpdatedAt: timePointer(row.GithubUpdatedAt),
		PushedAt: timePointer(row.PushedAt), SyncedAt: timePointer(row.SyncedAt),
		OpenIssues: intPointer(row.OpenIssues), DefaultBranch: row.DefaultBranch.String,
		Topics: topics, Homepage: textPointer(row.Homepage), Archived: row.Archived,
		DataAvailable: row.SyncedAt.Valid && row.Stars.Valid,
		GitHubID:      intPointer(row.GithubID), GitHubName: textPointer(row.GithubName), FullName: textPointer(row.GithubFullName),
		HTMLURL: textPointer(row.HtmlUrl), SubscribersCount: intPointer(row.SubscribersCount),
		Disabled: row.Disabled, Visibility: textPointer(row.Visibility), Fork: row.IsFork, IsTemplate: row.IsTemplate,
		CloneURL: textPointer(row.CloneUrl), SSHURL: textPointer(row.SshUrl),
	}
	if row.OwnerLogin.Valid || row.OwnerAvatarUrl.Valid {
		p.Owner = &catalogapi.Owner{Login: row.OwnerLogin.String, AvatarURL: row.OwnerAvatarUrl.String}
	}
	return p
}

// GetProject resolves both the stable application ID and the current GitHub path.
func (r *Repository) GetProject(ctx context.Context, path string) (catalogapi.Project, error) {
	row, err := r.queries.GetProjectByPath(ctx, path)
	if errors.Is(err, sql.ErrNoRows) {
		return catalogapi.Project{}, catalogapi.ErrNotFound
	}
	if err != nil {
		return catalogapi.Project{}, err
	}
	return projectFromRow(row), nil
}

// ProjectsByIDs hydrates search results using this module's private catalog model.
func (r *Repository) ProjectsByIDs(ctx context.Context, ids []string) ([]catalogapi.Project, error) {
	var rows []projectCatalogRow
	if err := r.database.WithContext(ctx).Where("id IN ? AND visibility = 'public'", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]catalogapi.Project, 0, len(rows))
	for _, row := range rows {
		items = append(items, projectFromRow(row))
	}
	return items, nil
}

// ProjectRecordsByIDs hydrates projects together with synchronization health.
func (r *Repository) ProjectRecordsByIDs(ctx context.Context, ids []string) ([]catalogapi.ProjectRecord, error) {
	var rows []projectCatalogRow
	if err := r.database.WithContext(ctx).Where("id IN ? AND visibility = 'public'", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	records := make([]catalogapi.ProjectRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, catalogapi.ProjectRecord{Project: projectFromRow(row), SyncFailed: row.SyncFailed})
	}
	return records, nil
}

// ExistingProjectsByGitHubIDs resolves stable application IDs for ranking imports.
func (r *Repository) ExistingProjectsByGitHubIDs(ctx context.Context, ids []int64) (map[int64]string, error) {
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

// GetProjectByGitHubID resolves a project from its numeric GitHub identity.
func (r *Repository) GetProjectByGitHubID(ctx context.Context, githubID int64) (catalogapi.Project, error) {
	var row projectCatalogRow
	result := r.database.WithContext(ctx).Where("github_id = ?", githubID).First(&row)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return catalogapi.Project{}, catalogapi.ErrNotFound
	}
	if result.Error != nil {
		return catalogapi.Project{}, result.Error
	}
	return projectFromRow(row), nil
}
