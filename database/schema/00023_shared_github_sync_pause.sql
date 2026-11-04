-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_sync_control RENAME TO github_api_sync_control;
UPDATE github_api_sync_control c SET paused_until=GREATEST(c.paused_until,r.paused_until)
FROM readme_sync_control r WHERE c.singleton=true AND r.singleton=true;
UPDATE readme_sync_control r SET paused_until=c.paused_until
FROM github_api_sync_control c WHERE c.singleton=true AND r.singleton=true;
COMMENT ON TABLE github_api_sync_control IS 'Shared background GitHub API rate-limit pause for metadata, README and rankings';

-- +goose Down
UPDATE readme_sync_control r SET paused_until=GREATEST(c.paused_until,r.paused_until)
FROM github_api_sync_control c WHERE c.singleton=true AND r.singleton=true;
ALTER TABLE github_api_sync_control RENAME TO project_sync_control;
