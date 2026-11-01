-- +goose Up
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

COMMENT ON TABLE project_star_history IS 'Weekly star history from the official GitHub stargazers/history API';
COMMENT ON COLUMN project_star_history.project_id IS 'Stable application project identifier';
COMMENT ON COLUMN project_star_history.week_start IS 'API week value, preserved as a Unix timestamp in seconds; provider day boundaries are not guaranteed to align with UTC';
COMMENT ON COLUMN project_star_history.weekly_total IS 'API total value: stars created during this week, not cumulative repository stars';
COMMENT ON COLUMN project_star_history.daily_counts IS 'API days array: seven nonnegative counts from Sunday through Saturday';
COMMENT ON COLUMN project_star_history.fetched_at IS 'Time this weekly record was last fetched successfully; refresh by replacement, not addition';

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

COMMENT ON TABLE project_trending_stats IS 'Derived growth totals for the collected project pool, not official GitHub Trending rankings';
COMMENT ON COLUMN project_trending_stats.project_id IS 'Stable application project identifier';
COMMENT ON COLUMN project_trending_stats.stars_today IS 'Stars created in the latest provider calendar day; NULL means unavailable, zero means confirmed no growth';
COMMENT ON COLUMN project_trending_stats.stars_7d IS 'Stars created across the latest seven provider calendar days, including the current day';
COMMENT ON COLUMN project_trending_stats.stars_30d IS 'Stars created across the latest thirty provider calendar days, including the current day';
COMMENT ON COLUMN project_trending_stats.calculated_at IS 'Last successful calculation time; NULL before the first successful calculation';
COMMENT ON COLUMN project_trending_stats.sync_attempted_at IS 'Most recent star-history synchronization attempt time';
COMMENT ON COLUMN project_trending_stats.sync_failed IS 'Whether the most recent attempt failed; failures must preserve previously successful totals';

-- +goose Down
DROP TABLE project_trending_stats;
DROP TABLE project_star_history;
