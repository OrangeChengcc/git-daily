-- +goose Up
CREATE TABLE daily_recommendations (
    recommendation_date date NOT NULL,
    position smallint NOT NULL CHECK (position > 0),
    project_id text NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
    PRIMARY KEY (recommendation_date, position),
    UNIQUE (recommendation_date, project_id)
);

CREATE INDEX daily_recommendations_project_date_idx
    ON daily_recommendations (project_id, recommendation_date DESC);

COMMENT ON TABLE daily_recommendations IS 'Published daily selections in Asia/Shanghai; membership and order are immutable, project metadata remains live';
COMMENT ON COLUMN daily_recommendations.project_id IS 'Stable application identifier; repository renames do not change this relationship';
COMMENT ON COLUMN daily_recommendations.recommendation_date IS 'Publication day; the preceding 30 calendar days determine project cooldown';

-- +goose Down
DROP TABLE daily_recommendations;
