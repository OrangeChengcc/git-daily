-- +goose Up
SET LOCAL lock_timeout = '5s';
DROP TABLE search_inspirations;

-- +goose Down
-- Structure only: custom editorial content requires a pre-upgrade backup.
SET LOCAL lock_timeout = '5s';
CREATE TABLE search_inspirations (
    id bigserial PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z][a-z0-9-]{0,63}$'),
    label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 60 AND btrim(label) <> ''),
    search_query text NOT NULL CHECK (char_length(search_query) BETWEEN 1 AND 120 AND btrim(search_query) <> ''),
    lane smallint NOT NULL DEFAULT 1 CHECK (lane >= 1),
    position integer NOT NULL DEFAULT 0 CHECK (position >= 0),
    is_highlighted boolean NOT NULL DEFAULT false,
    is_enabled boolean NOT NULL DEFAULT true,
    starts_at timestamptz,
    ends_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (starts_at IS NULL OR ends_at IS NULL OR ends_at > starts_at)
);

CREATE INDEX search_inspirations_enabled_order_idx
    ON search_inspirations (lane, position, id)
    WHERE is_enabled;

COMMENT ON TABLE search_inspirations IS 'Editable search-page inspiration marquee content';
COMMENT ON COLUMN search_inspirations.slug IS 'Stable content key for idempotent seed imports; independent of display copy';
COMMENT ON COLUMN search_inspirations.label IS 'Plain text displayed in the floating inspiration pill';
COMMENT ON COLUMN search_inspirations.search_query IS 'Search input submitted when the pill is clicked';
COMMENT ON COLUMN search_inspirations.lane IS 'Marquee row, starting at 1; the current page uses rows 1 through 4';
COMMENT ON COLUMN search_inspirations.position IS 'Ascending order within a row; ties are ordered by id';
COMMENT ON COLUMN search_inspirations.starts_at IS 'Inclusive display start; NULL means no start restriction';
COMMENT ON COLUMN search_inspirations.ends_at IS 'Exclusive display end; NULL means no expiry';
