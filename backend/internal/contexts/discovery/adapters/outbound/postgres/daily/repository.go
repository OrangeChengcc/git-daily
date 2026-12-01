package postgres

import (
	"context"
	"fmt"

	"gitdaily/api/internal/contexts/discovery/application/queries/listdaily"
	"gitdaily/api/internal/contexts/discovery/application/usecases/generatedaily"

	"gitdaily/api/internal/contexts/discovery/domain"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	"gorm.io/gorm"
)

// ProjectCatalog is the subset of Catalog operations this adapter needs.
type ProjectCatalog interface {
	PublicProjectIDs(context.Context, []string) ([]string, error)
	ProjectRecordsByIDs(context.Context, []string) ([]catalogapi.ProjectRecord, error)
}

type Repository struct {
	database *gorm.DB
	catalog  ProjectCatalog
}

func NewRepository(database *gorm.DB, catalog ProjectCatalog) *Repository {
	return &Repository{database: database, catalog: catalog}
}

func (r *Repository) PublicProjectIDs(ctx context.Context, ids []string) ([]string, error) {
	return r.catalog.PublicProjectIDs(ctx, ids)
}

func (r *Repository) ReadDaily(ctx context.Context, date string) (listdaily.DailyResult, error) {
	var rows []dailyRecommendationRow
	if err := r.database.WithContext(ctx).Where("recommendation_date = ?::date", date).Order("position").Find(&rows).Error; err != nil {
		return listdaily.DailyResult{}, err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ProjectID
	}
	records, err := r.catalog.ProjectRecordsByIDs(ctx, ids)
	if err != nil {
		return listdaily.DailyResult{}, err
	}
	byID := make(map[string]catalogapi.ProjectRecord, len(records))
	for _, record := range records {
		byID[record.Project.ID] = record
	}
	result := listdaily.DailyResult{Date: date, Projects: make([]catalogapi.Project, 0, len(rows))}
	for _, row := range rows {
		record, ok := byID[row.ProjectID]
		if !ok {
			result.Unavailable = true
			continue
		}
		result.Projects = append(result.Projects, record.Project)
		result.Unavailable = result.Unavailable || record.SyncFailed || !record.Project.DataAvailable
	}
	return result, nil
}

func (r *Repository) PublishDaily(ctx context.Context, date string, choose func([]domain.DailyCandidate) []string) (generatedaily.GenerationResult, error) {
	result := generatedaily.GenerationResult{Date: date}
	err := r.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Keep publication independent from README rendering's session lock (714203505).
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(current_schema()), 714203507)").Error; err != nil {
			return err
		}
		var existing int64
		if err := tx.Model(&dailyRecommendationRow{}).Where("recommendation_date = ?::date", date).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			result.Count = int(existing)
			return nil
		}
		var rows []dailyCandidateRow
		if err := tx.Raw(listDailyCandidates, date, date).Scan(&rows).Error; err != nil {
			return err
		}
		candidates := make([]domain.DailyCandidate, len(rows))
		allowed := make(map[string]bool, len(rows))
		for i, row := range rows {
			candidates[i] = domain.DailyCandidate{ProjectID: row.ProjectID, Stars: row.Stars}
			allowed[row.ProjectID] = true
		}
		ids := choose(candidates)
		if len(ids) == 0 {
			return nil
		}
		day, err := time.Parse("2006-01-02", date)
		if err != nil {
			return err
		}
		entries := make([]dailyRecommendationRow, len(ids))
		for i, id := range ids {
			if !allowed[id] || i >= 32767 {
				return fmt.Errorf("invalid daily recommendation selection")
			}
			entries[i] = dailyRecommendationRow{RecommendationDate: day, Position: int16(i + 1), ProjectID: id}
		}
		if err := tx.Create(&entries).Error; err != nil {
			return err
		}
		result.Count, result.Created = len(entries), true
		return nil
	})
	if err != nil {
		return generatedaily.GenerationResult{Date: date}, err
	}
	return result, nil
}
