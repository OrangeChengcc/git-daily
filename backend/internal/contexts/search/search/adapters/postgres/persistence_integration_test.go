package postgres

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestInspirationPersistenceIntegration(t *testing.T) {
	ctx, database := testutil.Database(t)
	q := newQueries(database)

	row, err := q.CreateSearchInspiration(ctx, createSearchInspirationParams{Slug: "orm-check", Label: "测试", SearchQuery: "go", Lane: 1, Position: 9, IsHighlighted: true, IsEnabled: true})
	if err != nil || row.ID == 0 || !row.CreatedAt.Valid {
		t.Fatal("create inspiration with database defaults", row, err)
	}
	row, err = q.UpdateSearchInspiration(ctx, updateSearchInspirationParams{ID: row.ID, Slug: row.Slug, Label: row.Label, SearchQuery: row.SearchQuery, Lane: 1, Position: 0, IsEnabled: false, IsHighlighted: false})
	if err != nil || row.IsEnabled || row.IsHighlighted || row.Position != 0 {
		t.Fatal("GORM updates must include false and zero values", row, err)
	}
	active, err := q.ListActiveSearchInspirations(ctx)
	if err != nil || len(active) != 0 {
		t.Fatal("disabled content must stay hidden", active, err)
	}
	listed, err := q.ListSearchInspirations(ctx)
	if err != nil || len(listed) != 1 || listed[0].ID != row.ID {
		t.Fatal("admin listing", listed, err)
	}
	count, err := q.DeleteSearchInspiration(ctx, row.ID)
	if err != nil || count != 1 {
		t.Fatal("delete inspiration", count, err)
	}
	_, err = q.UpdateSearchInspiration(ctx, updateSearchInspirationParams{ID: row.ID})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("missing updates must preserve the repository error contract", err)
	}

	expired := pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true}
	if _, err := q.CreateSearchInspiration(ctx, createSearchInspirationParams{Slug: "expired", Label: "expired", SearchQuery: "go", Lane: 1, IsEnabled: true, EndsAt: expired}); err != nil {
		t.Fatal(err)
	}
	active, err = q.ListActiveSearchInspirations(ctx)
	if err != nil || len(active) != 0 {
		t.Fatal("expired content must stay hidden", active, err)
	}
}
