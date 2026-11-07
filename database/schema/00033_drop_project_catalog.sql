-- +goose Up
SET LOCAL lock_timeout = '5s';
-- IF EXISTS also supports local installations that removed this unused view
-- before applying the complete pending migration sequence.
DROP VIEW IF EXISTS project_catalog;

-- +goose Down
CREATE VIEW project_catalog AS SELECT p.* FROM projects p;
COMMENT ON VIEW project_catalog IS 'Compatibility read view over projects, including its application-owned introduction';
