package postgres

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (q *queries) CreateSearchInspiration(ctx context.Context, arg createSearchInspirationParams) (searchInspirationRow, error) {
	row := searchInspirationRow{Slug: arg.Slug, Label: arg.Label, SearchQuery: arg.SearchQuery, Lane: arg.Lane, Position: arg.Position, IsHighlighted: arg.IsHighlighted, IsEnabled: arg.IsEnabled, StartsAt: arg.StartsAt, EndsAt: arg.EndsAt}
	err := q.db.WithContext(ctx).Select("Slug", "Label", "SearchQuery", "Lane", "Position", "IsHighlighted", "IsEnabled", "StartsAt", "EndsAt").Clauses(clause.Returning{}).Create(&row).Error
	return row, err
}

func (q *queries) DeleteSearchInspiration(ctx context.Context, id int64) (int64, error) {
	result := q.db.WithContext(ctx).Where("id = ?", id).Delete(&searchInspirationRow{})
	return result.RowsAffected, result.Error
}

func (q *queries) ListActiveSearchInspirations(ctx context.Context) ([]listActiveSearchInspirationsRow, error) {
	var rows []searchInspirationRow
	err := q.db.WithContext(ctx).Where("is_enabled AND (starts_at IS NULL OR starts_at <= now()) AND (ends_at IS NULL OR ends_at > now())").Order("lane").Order("position").Order("id").Find(&rows).Error
	items := make([]listActiveSearchInspirationsRow, 0, len(rows))
	for _, row := range rows {
		items = append(items, listActiveSearchInspirationsRow{ID: row.ID, Label: row.Label, SearchQuery: row.SearchQuery, Lane: row.Lane, Position: row.Position, IsHighlighted: row.IsHighlighted})
	}
	return items, err
}

func (q *queries) ListSearchInspirations(ctx context.Context) ([]searchInspirationRow, error) {
	var items []searchInspirationRow
	err := q.db.WithContext(ctx).Order("lane").Order("position").Order("id").Find(&items).Error
	return items, err
}

func (q *queries) UpdateSearchInspiration(ctx context.Context, arg updateSearchInspirationParams) (searchInspirationRow, error) {
	var row searchInspirationRow
	result := q.db.WithContext(ctx).Model(&row).Where("id = ?", arg.ID).Clauses(clause.Returning{}).Updates(map[string]any{
		"slug": arg.Slug, "label": arg.Label, "search_query": arg.SearchQuery, "lane": arg.Lane, "position": arg.Position,
		"is_highlighted": arg.IsHighlighted, "is_enabled": arg.IsEnabled, "starts_at": arg.StartsAt, "ends_at": arg.EndsAt, "updated_at": gorm.Expr("now()"),
	})
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}
