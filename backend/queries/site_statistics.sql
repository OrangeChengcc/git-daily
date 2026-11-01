-- name: GetSiteStatistics :one
SELECT visits.value AS total_visits, registrations.value AS total_registered_users
FROM site_counters AS visits CROSS JOIN site_counters AS registrations
WHERE visits.name = 'visits' AND registrations.name = 'registrations';

-- name: RecordSiteVisit :exec
WITH accepted AS (
    INSERT INTO site_visits (id) VALUES ($1)
    ON CONFLICT (id) DO NOTHING
    RETURNING id
)
UPDATE site_counters SET value = value + 1
WHERE name = 'visits' AND EXISTS (SELECT 1 FROM accepted);
