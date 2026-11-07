-- +goose Up
SET LOCAL lock_timeout = '5s';
-- Pauses are now shared in process memory; project task state is untouched.
DROP TABLE readme_sync_control;
DROP TABLE github_api_sync_control;

-- +goose Down
CREATE TABLE github_api_sync_control (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 paused_until timestamptz
);
INSERT INTO github_api_sync_control(singleton) VALUES(true);
CREATE TABLE readme_sync_control (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 paused_until timestamptz
);
INSERT INTO readme_sync_control(singleton) VALUES(true);
COMMENT ON TABLE github_api_sync_control IS 'Shared background GitHub API rate-limit pause for metadata, README and rankings';
COMMENT ON TABLE readme_sync_control IS 'Shared GitHub README rate-limit pause, persisted across worker restarts';
