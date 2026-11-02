-- name: GetSiteStatistics :one
SELECT COALESCE(sum(new_visits), 0)::bigint AS total_visits,
       COALESCE(sum(new_registrations), 0)::bigint AS total_registered_users
FROM site_daily_statistics;

-- name: RecordSiteVisit :exec
INSERT INTO site_daily_statistics (statistic_date, new_visits)
VALUES ((now() AT TIME ZONE 'Asia/Shanghai')::date, 1)
ON CONFLICT (statistic_date) DO UPDATE
SET new_visits = site_daily_statistics.new_visits + 1;
