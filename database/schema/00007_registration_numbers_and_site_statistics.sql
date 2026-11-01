-- +goose Up
ALTER TABLE users ADD COLUMN registration_number bigint;

WITH numbered AS (
    SELECT id, row_number() OVER (ORDER BY created_at, id) AS number
    FROM users
)
UPDATE users SET registration_number = numbered.number
FROM numbered WHERE users.id = numbered.id;

ALTER TABLE users ALTER COLUMN registration_number SET NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_registration_number_key UNIQUE (registration_number);
ALTER TABLE users ADD CONSTRAINT users_registration_number_positive CHECK (registration_number > 0);

CREATE TABLE site_counters (
    name text PRIMARY KEY CHECK (name IN ('visits', 'registrations')),
    value bigint NOT NULL CHECK (value >= 0)
);

INSERT INTO site_counters (name, value) VALUES ('visits', 0);
INSERT INTO site_counters (name, value) SELECT 'registrations', count(*) FROM users;

CREATE TABLE site_visits (
    id uuid PRIMARY KEY,
    visited_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON COLUMN users.registration_number IS 'Permanent registration ordinal, allocated transactionally only for a newly created account';
COMMENT ON TABLE site_counters IS 'Durable cumulative totals; registration count is not reduced when accounts are removed';
COMMENT ON TABLE site_visits IS 'One random ID per browser document load, for idempotent visit counting; contains no user IDs or IP addresses';

-- +goose Down
DROP TABLE site_visits;
DROP TABLE site_counters;
ALTER TABLE users DROP COLUMN registration_number;
