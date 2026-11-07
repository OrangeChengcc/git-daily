package projects

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
)

func (r *Repository) ReadDaily(ctx context.Context, date string) (DailyResult, error) {
	var rows []projectCatalogRow
	err := r.database.WithContext(ctx).Table("project_catalog p").Select("p.*").
		Joins("JOIN daily_recommendations d ON d.project_id = p.id").
		Where("d.recommendation_date = ?::date", date).Order("d.position").Scan(&rows).Error
	result := DailyResult{Date: date, Projects: make([]Project, 0, len(rows))}
	for _, row := range rows {
		result.Projects = append(result.Projects, projectFromRow(row))
		result.Unavailable = result.Unavailable || row.SyncFailed || !row.SyncedAt.Valid || !row.Stars.Valid
	}
	return result, err
}

func (r *Repository) PublishDaily(ctx context.Context, date string, choose func([]DailyCandidate) []string) (DailyGenerationResult, error) {
	result := DailyGenerationResult{Date: date}
	err := r.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Coordinate every publication day, so concurrent dates cannot bypass cooldown.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(current_schema()), 714203505)").Error; err != nil {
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
		candidates := make([]DailyCandidate, len(rows))
		allowed := make(map[string]bool, len(rows))
		for i, row := range rows {
			candidates[i] = DailyCandidate{ProjectID: row.ProjectID, Stars: row.Stars}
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
		return DailyGenerationResult{Date: date}, err
	}
	return result, nil
}
