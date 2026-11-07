package projects

const listDailyCandidates = `SELECT p.id AS project_id, p.stars FROM project_catalog p
WHERE p.synced_at IS NOT NULL AND p.stars >= 1000
  AND p.visibility = 'public' AND NOT p.archived AND NOT p.disabled
  AND (btrim(p.description) <> '' OR btrim(COALESCE(p.github_description, '')) <> '')
  AND NOT EXISTS (SELECT 1 FROM daily_recommendations d
    WHERE d.project_id = p.id AND d.recommendation_date >= ?::date - 30
      AND d.recommendation_date < ?::date)
ORDER BY p.id`
