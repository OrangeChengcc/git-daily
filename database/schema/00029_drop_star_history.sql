-- +goose Up
-- Star History is no longer part of the product. The official Trending page
-- uses the GitHub Trending snapshot and current project metadata instead.
DROP TABLE project_trending_stats;
DROP TABLE project_star_history;

-- +goose Down
-- Historical Star History data cannot be reconstructed from current project
-- metadata. Restore it from a database backup if this migration is reverted.
CREATE TABLE project_star_history (
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    week_start bigint NOT NULL CHECK (week_start >= 0),
    weekly_total bigint NOT NULL CHECK (weekly_total >= 0),
    daily_counts bigint[] NOT NULL,
    fetched_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, week_start),
    CONSTRAINT project_star_history_daily_counts_check CHECK (
        array_ndims(daily_counts) = 1
        AND array_lower(daily_counts, 1) = 1
        AND cardinality(daily_counts) = 7
        AND array_position(daily_counts, NULL) IS NULL
        AND 0 <= ALL(daily_counts)
    )
);

CREATE TABLE project_trending_stats (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    stars_today bigint CHECK (stars_today >= 0),
    stars_7d bigint CHECK (stars_7d >= 0),
    stars_30d bigint CHECK (stars_30d >= 0),
    calculated_at timestamptz,
    sync_attempted_at timestamptz,
    sync_failed boolean NOT NULL DEFAULT false
);

CREATE INDEX project_trending_stats_today_idx ON project_trending_stats (stars_today DESC NULLS LAST, project_id);
CREATE INDEX project_trending_stats_7d_idx ON project_trending_stats (stars_7d DESC NULLS LAST, project_id);
CREATE INDEX project_trending_stats_30d_idx ON project_trending_stats (stars_30d DESC NULLS LAST, project_id);
