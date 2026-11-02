-- +goose Up
CREATE TABLE site_daily_statistics (
    statistic_date date PRIMARY KEY,
    new_visits bigint NOT NULL DEFAULT 0 CHECK (new_visits >= 0),
    new_registrations bigint NOT NULL DEFAULT 0 CHECK (new_registrations >= 0)
);

INSERT INTO site_daily_statistics (statistic_date, new_visits)
SELECT (visited_at AT TIME ZONE 'Asia/Shanghai')::date, count(*)
FROM site_visits
GROUP BY 1;

INSERT INTO site_daily_statistics (statistic_date, new_registrations)
SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date, count(*)
FROM users
GROUP BY 1
ON CONFLICT (statistic_date) DO UPDATE
SET new_registrations = EXCLUDED.new_registrations;

-- Deleted accounts or missing legacy events have no recoverable event date.
-- Keep any unassigned cumulative totals in the migration day's bucket.
INSERT INTO site_daily_statistics (statistic_date, new_visits, new_registrations)
SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date,
    GREATEST((SELECT value FROM site_counters WHERE name = 'visits') -
        COALESCE((SELECT sum(new_visits) FROM site_daily_statistics), 0), 0)::bigint,
    GREATEST((SELECT value FROM site_counters WHERE name = 'registrations') -
        COALESCE((SELECT sum(new_registrations) FROM site_daily_statistics), 0), 0)::bigint
ON CONFLICT (statistic_date) DO UPDATE
SET new_visits = site_daily_statistics.new_visits + EXCLUDED.new_visits,
    new_registrations = site_daily_statistics.new_registrations + EXCLUDED.new_registrations;

COMMENT ON TABLE site_daily_statistics IS 'Daily new visits and registrations in Asia/Shanghai; contains no visit UUIDs or event timestamps';

DROP TABLE site_visits;
DROP TABLE site_counters;

-- +goose Down
CREATE TABLE site_counters (
    name text PRIMARY KEY CHECK (name IN ('visits', 'registrations')),
    value bigint NOT NULL CHECK (value >= 0)
);
INSERT INTO site_counters (name, value)
SELECT 'visits', COALESCE(sum(new_visits), 0)::bigint FROM site_daily_statistics
UNION ALL
SELECT 'registrations', COALESCE(sum(new_registrations), 0)::bigint FROM site_daily_statistics;

-- Individual events were discarded and cannot be reconstructed on rollback.
CREATE TABLE site_visits (
    id uuid PRIMARY KEY,
    visited_at timestamptz NOT NULL DEFAULT now()
);
DROP TABLE site_daily_statistics;
