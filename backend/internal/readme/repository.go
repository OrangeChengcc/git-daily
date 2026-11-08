package readme

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/projecttasks"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
)

type Repository struct {
	database *gorm.DB
	queries  *queries
}

func NewRepository(database *gorm.DB) *Repository {
	return &Repository{database: database, queries: newQueries(database)}
}

func (r *Repository) snapshot(ctx context.Context, projectID string) (projectReadmeRow, error) {
	return r.queries.GetProjectReadme(ctx, projectID)
}

func (r *Repository) listMediaRows(ctx context.Context, projectID string) ([]listCurrentProjectReadmeMediaRow, error) {
	items, err := r.queries.ListCurrentProjectReadmeMedia(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []listCurrentProjectReadmeMediaRow{}
	}
	return items, nil
}

func (r *Repository) Save(ctx context.Context, projectID, sourceURL, commitSHA, hash, content string, media []Media) error {
	rendered, err := RenderHTML(content, sourceURL)
	if err != nil {
		return err
	}
	tx := r.database.WithContext(ctx).Begin()
	err = tx.Error
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var public bool
	if err := tx.Raw("SELECT visibility='public' FROM projects WHERE id=? FOR SHARE", projectID).Row().Scan(&public); err != nil {
		return err
	}
	if !public {
		return nil
	}
	queries := r.queries.WithTx(tx)
	if err := saveSnapshot(ctx, queries, projectID, sourceURL, commitSHA, hash, content, rendered, media); err != nil {
		return err
	}
	return tx.Commit().Error
}

func saveSnapshot(ctx context.Context, queries *queries, projectID, sourceURL, commitSHA, hash, content, rendered string, media []Media) error {
	if err := queries.UpsertProjectReadme(ctx, upsertProjectReadmeParams{
		ProjectID: projectID, SourceUrl: sourceURL, CommitSha: text(commitSHA), ContentHash: hash,
		Content: content, ContentBytes: int32(len([]byte(content))), Etag: pgtype.Text{}, FetchedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	}); err != nil {
		return err
	}
	if err := queries.UpsertProjectReadmeRender(ctx, upsertProjectReadmeRenderParams{
		ProjectID: projectID, ReadmeHash: hash, SourceUrl: sourceURL, RendererVersion: rendererVersion, Html: rendered,
	}); err != nil {
		return err
	}
	if err := queries.DeleteProjectReadmeMedia(ctx, projectID); err != nil {
		return err
	}
	for index, item := range media {
		if err := queries.InsertProjectReadmeMedia(ctx, insertProjectReadmeMediaParams{
			ProjectID: projectID, ReadmeHash: hash, Position: int32(index), Kind: item.Kind, Url: item.URL,
			AltText: text(item.AltText), Title: text(item.Title), Recommended: item.Recommended,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SaveChecked publishes the snapshot and its seven-day schedule atomically.
// Identical input and render version only change sync state, not content rows.
func (r *Repository) SaveChecked(ctx context.Context, projectID, sourceURL, commitSHA, hash, content string, checkedAt, nextCheckAt time.Time) error {
	return r.saveChecked(ctx, projectID, sourceURL, commitSHA, hash, content, checkedAt, nextCheckAt, nil)
}
func (r *Repository) SaveClaimed(ctx context.Context, c SyncCandidate, sourceURL, commitSHA, hash, content string, checkedAt, nextCheckAt time.Time) error {
	return r.saveChecked(ctx, c.ID, sourceURL, commitSHA, hash, content, checkedAt, nextCheckAt, &c.Claim)
}
func (r *Repository) saveChecked(ctx context.Context, projectID, sourceURL, commitSHA, hash, content string, checkedAt, nextCheckAt time.Time, claim *projecttasks.Claim) error {
	tx := r.database.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var public bool
	if err := tx.Raw("SELECT visibility='public' FROM projects WHERE id=? FOR SHARE", projectID).Row().Scan(&public); err != nil {
		return err
	}
	if !public {
		return nil
	}
	tasks := projecttasks.NewRepository(tx)
	if claim != nil {
		owned, err := tasks.Lock(ctx, *claim)
		if err != nil || !owned {
			return err
		}
	}
	queries := r.queries.WithTx(tx)
	existing, err := queries.GetProjectReadmeDetail(ctx, getProjectReadmeDetailParams{ProjectID: projectID, RendererVersion: rendererVersion})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err != nil || existing.ContentHash != hash || existing.SourceUrl != sourceURL || !existing.Html.Valid {
		rendered, err := RenderHTML(content, sourceURL)
		if err != nil {
			return err
		}
		if err := saveSnapshot(ctx, queries, projectID, sourceURL, commitSHA, hash, content, rendered, MediaFromHTML(rendered)); err != nil {
			return err
		}
	}
	if claim != nil {
		if err := tasks.Complete(ctx, *claim, projecttasks.Completion{CheckedAt: checkedAt, Result: "ready", NextRunAt: &nextCheckAt}); err != nil {
			return err
		}
	} else if err := tasks.CompleteExternal(ctx, projectID, projecttasks.Readme, checkedAt, nextCheckAt); err != nil {
		return err
	}
	return tx.Commit().Error
}

// A dedicated, schema-scoped session lock serializes README workers across
// instances without blocking repository metadata sync or holding a transaction
// open during GitHub requests.
func (r *Repository) TryLock(ctx context.Context, lockID int32) (func(), bool, error) {
	return postgres.TrySessionLock(ctx, r.database, lockID)
}

func dateTime(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

// SaveRender locks the README snapshot before publishing a background render.
// A concurrent sync may have changed its text or commit while it was rendered.
func (r *Repository) SaveRender(ctx context.Context, candidate RenderCandidate, rendered string) error {
	tx := r.database.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var public bool
	if err := tx.Raw("SELECT visibility='public' FROM projects WHERE id=? FOR SHARE", candidate.ProjectID).Row().Scan(&public); err != nil {
		return err
	}
	if !public {
		return nil
	}
	queries := r.queries.WithTx(tx)
	current, err := queries.LockProjectReadme(ctx, candidate.ProjectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.ContentHash != candidate.ContentHash || current.SourceUrl != candidate.SourceURL {
		return nil
	}
	if err := queries.UpsertProjectReadmeRender(ctx, upsertProjectReadmeRenderParams{
		ProjectID: candidate.ProjectID, ReadmeHash: candidate.ContentHash, SourceUrl: candidate.SourceURL,
		RendererVersion: rendererVersion, Html: rendered,
	}); err != nil {
		return err
	}
	// Media API follows the filtered HTML too, including version-only rebuilds.
	if err := queries.DeleteProjectReadmeMedia(ctx, candidate.ProjectID); err != nil {
		return err
	}
	for position, item := range MediaFromHTML(rendered) {
		if err := queries.InsertProjectReadmeMedia(ctx, insertProjectReadmeMediaParams{
			ProjectID: candidate.ProjectID, ReadmeHash: candidate.ContentHash, Position: int32(position),
			Kind: item.Kind, Url: item.URL, AltText: text(item.AltText), Title: text(item.Title), Recommended: item.Recommended,
		}); err != nil {
			return err
		}
	}
	return tx.Commit().Error
}

func text(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func (r *Repository) ReadDetail(ctx context.Context, id string, options DetailOptions) (*ReadmeDetail, string, error) {
	status := "pending"
	state, err := r.queries.GetReadmeSyncState(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, status, err
	}
	if err == nil {
		status = state.Status
	}
	snapshot, err := r.queries.GetProjectReadmeDetail(ctx, getProjectReadmeDetailParams{ProjectID: id, RendererVersion: rendererVersion, ExcludeContent: options.HTMLOnly})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, status, nil
	}
	if err != nil {
		return nil, status, err
	}
	if status == "pending" {
		status = "ready"
	}
	detail := &ReadmeDetail{Content: snapshot.Content, SourceURL: snapshot.SourceUrl, CommitSHA: optional(snapshot.CommitSha), ContentHash: snapshot.ContentHash, FetchedAt: snapshot.FetchedAt.Time}
	if snapshot.Html.Valid {
		detail.HTML = &snapshot.Html.String
	}
	return detail, status, nil
}

func (r *Repository) ReadMedia(ctx context.Context, id string) ([]MediaItem, error) {
	items, err := r.listMediaRows(ctx, id)
	if err != nil {
		return nil, err
	}
	media := make([]MediaItem, 0, len(items))
	for _, item := range items {
		media = append(media, MediaItem{Position: item.Position, Kind: item.Kind, URL: item.Url, AltText: optional(item.AltText), Title: optional(item.Title), Recommended: item.Recommended})
	}
	return media, nil
}

func optional(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func (r *Repository) RenderCandidates(ctx context.Context) ([]RenderCandidate, error) {
	rows, err := r.queries.ListReadmeRenderCandidates(ctx, rendererVersion)
	items := make([]RenderCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, RenderCandidate{v.ProjectID, v.SourceUrl, v.ContentHash, v.Content})
	}
	return items, err
}

func (r *Repository) Release(ctx context.Context, claims []projecttasks.Claim) error {
	return projecttasks.NewRepository(r.database).Release(ctx, claims)
}
func (r *Repository) Candidates(ctx context.Context, due time.Time, size int32, initial bool) ([]SyncCandidate, error) {
	claims, err := projecttasks.NewRepository(r.database).Claim(ctx, projecttasks.Readme, due, size, initial)
	if err != nil {
		return nil, err
	}
	var rows []readmeSyncProjectRow
	if err := r.database.WithContext(ctx).Raw("SELECT id, COALESCE(NULLIF(github_full_name,''),id) AS repository FROM projects WHERE id IN ?", readmeClaimIDs(claims)).Scan(&rows).Error; err != nil {
		return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
	}
	byID := make(map[string]string, len(rows))
	for _, row := range rows {
		byID[row.ID] = row.Repository
	}
	out := make([]SyncCandidate, 0, len(claims))
	for _, c := range claims {
		path, ok := byID[c.ProjectID]
		if !ok {
			return nil, projecttasks.ReleaseAfterError(ctx, r, claims, sql.ErrNoRows)
		}
		out = append(out, SyncCandidate{Claim: c, ID: c.ProjectID, Repository: path, FailureCount: c.FailureCount})
	}
	return out, nil
}

func readmeClaimIDs(claims []projecttasks.Claim) []string {
	ids := make([]string, len(claims))
	for i, c := range claims {
		ids[i] = c.ProjectID
	}
	return ids
}
func (r *Repository) CompleteClaim(ctx context.Context, c SyncCandidate, status string, checked, next time.Time) error {
	return projecttasks.NewRepository(r.database).Complete(ctx, c.Claim, projecttasks.Completion{CheckedAt: checked, Result: status, NextRunAt: &next})
}

func (r *Repository) FailClaim(ctx context.Context, c SyncCandidate, next time.Time, reason string) error {
	return projecttasks.NewRepository(r.database).Fail(ctx, c.Claim, next, reason)
}
