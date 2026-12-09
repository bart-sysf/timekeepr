-- +goose Up
CREATE TABLE time_entries (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    user_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    work_type_id TEXT NOT NULL,
    work_date TEXT NOT NULL CHECK (work_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    duration_minutes INTEGER NOT NULL CHECK (duration_minutes BETWEEN 1 AND 1440),
    start_time TEXT,
    end_time TEXT,
    end_next_day INTEGER CHECK (end_next_day IN (0, 1)),
    timezone TEXT,
    description TEXT NOT NULL,
    search_key TEXT NOT NULL,
    billable_override INTEGER CHECK (billable_override IN (0, 1)),
    is_billable INTEGER NOT NULL CHECK (is_billable IN (0, 1)),
    processed_at TEXT,
    processed_by TEXT REFERENCES users (id),
    deleted_at TEXT,
    deleted_by TEXT REFERENCES users (id),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    created_source TEXT NOT NULL CHECK (created_source IN ('ui', 'api', 'mcp', 'cli')),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    updated_source TEXT NOT NULL CHECK (updated_source IN ('ui', 'api', 'mcp', 'cli')),
    UNIQUE (organization_id, id),
    CHECK ((start_time IS NULL) = (end_time IS NULL)
       AND (start_time IS NULL) = (end_next_day IS NULL)
       AND (start_time IS NULL) = (timezone IS NULL)),
    CHECK ((processed_at IS NULL) = (processed_by IS NULL)),
    CHECK (processed_at IS NULL OR is_billable = 1),
    CHECK ((deleted_at IS NULL) = (deleted_by IS NULL)),
    FOREIGN KEY (organization_id, user_id) REFERENCES organization_memberships (organization_id, user_id),
    FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id),
    FOREIGN KEY (organization_id, work_type_id) REFERENCES work_types (organization_id, id)
);
CREATE INDEX time_entries_org_date ON time_entries (organization_id, work_date);
CREATE INDEX time_entries_org_project_date ON time_entries (organization_id, project_id, work_date);
CREATE INDEX time_entries_org_user_date ON time_entries (organization_id, user_id, work_date);
CREATE INDEX time_entries_outstanding ON time_entries (organization_id, work_date)
    WHERE is_billable = 1 AND processed_at IS NULL AND deleted_at IS NULL;

CREATE TABLE mileage_entries (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    user_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    work_date TEXT NOT NULL CHECK (work_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    distance_meters INTEGER NOT NULL CHECK (distance_meters BETWEEN 1 AND 2000000),
    origin TEXT NOT NULL,
    destination TEXT NOT NULL,
    return_trip INTEGER NOT NULL CHECK (return_trip IN (0, 1)),
    purpose TEXT NOT NULL,
    search_key TEXT NOT NULL,
    billable_override INTEGER CHECK (billable_override IN (0, 1)),
    is_billable INTEGER NOT NULL CHECK (is_billable IN (0, 1)),
    processed_at TEXT,
    processed_by TEXT REFERENCES users (id),
    deleted_at TEXT,
    deleted_by TEXT REFERENCES users (id),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    created_source TEXT NOT NULL CHECK (created_source IN ('ui', 'api', 'mcp', 'cli')),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    updated_source TEXT NOT NULL CHECK (updated_source IN ('ui', 'api', 'mcp', 'cli')),
    UNIQUE (organization_id, id),
    CHECK ((processed_at IS NULL) = (processed_by IS NULL)),
    CHECK (processed_at IS NULL OR is_billable = 1),
    CHECK ((deleted_at IS NULL) = (deleted_by IS NULL)),
    FOREIGN KEY (organization_id, user_id) REFERENCES organization_memberships (organization_id, user_id),
    FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id)
);
CREATE INDEX mileage_entries_org_date ON mileage_entries (organization_id, work_date);
CREATE INDEX mileage_entries_org_project_date ON mileage_entries (organization_id, project_id, work_date);
CREATE INDEX mileage_entries_org_user_date ON mileage_entries (organization_id, user_id, work_date);
CREATE INDEX mileage_entries_outstanding ON mileage_entries (organization_id, work_date)
    WHERE is_billable = 1 AND processed_at IS NULL AND deleted_at IS NULL;

CREATE TABLE idempotency_keys (
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    principal TEXT NOT NULL,
    operation TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_digest TEXT NOT NULL,
    response_status INTEGER NOT NULL,
    response_body TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (organization_id, principal, operation, idempotency_key)
);
CREATE INDEX idempotency_keys_org_created ON idempotency_keys (organization_id, created_at);

-- +goose Down
DROP TABLE idempotency_keys;
DROP TABLE mileage_entries;
DROP TABLE time_entries;
