-- +goose Up
CREATE TABLE annual_hours_targets (
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    user_id TEXT NOT NULL,
    year INTEGER NOT NULL CHECK (year BETWEEN 1900 AND 9999),
    target_minutes INTEGER NOT NULL CHECK (target_minutes BETWEEN 1 AND 527040),
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    PRIMARY KEY (organization_id, user_id, year),
    FOREIGN KEY (organization_id, user_id) REFERENCES organization_memberships (organization_id, user_id)
);
CREATE INDEX annual_hours_targets_org_year ON annual_hours_targets (organization_id, year);

-- +goose Down
DROP INDEX annual_hours_targets_org_year;
DROP TABLE annual_hours_targets;
