-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE INDEX projects_lower_id_idx ON projects (lower(id));
CREATE INDEX projects_lower_github_full_name_idx ON projects (lower(github_full_name));
CREATE INDEX projects_lower_repository_path_idx ON projects (lower(COALESCE(NULLIF(github_full_name, ''), id)));

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP INDEX projects_lower_repository_path_idx;
DROP INDEX projects_lower_github_full_name_idx;
DROP INDEX projects_lower_id_idx;
