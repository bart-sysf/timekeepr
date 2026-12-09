-- +goose Up
ALTER TABLE organizations ADD COLUMN version INTEGER NOT NULL DEFAULT 1;

CREATE TABLE customers (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    archived_at TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    created_source TEXT NOT NULL CHECK (created_source IN ('ui', 'api', 'mcp', 'cli')),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    updated_source TEXT NOT NULL CHECK (updated_source IN ('ui', 'api', 'mcp', 'cli')),
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX customers_active_name ON customers (organization_id, name_key) WHERE archived_at IS NULL;

CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    customer_id TEXT,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    time_billable_default INTEGER NOT NULL CHECK (time_billable_default IN (0, 1)),
    mileage_billable_default INTEGER NOT NULL CHECK (mileage_billable_default IN (0, 1)),
    archived_at TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    created_source TEXT NOT NULL CHECK (created_source IN ('ui', 'api', 'mcp', 'cli')),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    updated_source TEXT NOT NULL CHECK (updated_source IN ('ui', 'api', 'mcp', 'cli')),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, customer_id) REFERENCES customers (organization_id, id)
);
CREATE UNIQUE INDEX projects_active_name ON projects (organization_id, COALESCE(customer_id, ''), name_key) WHERE archived_at IS NULL;
CREATE INDEX projects_customer ON projects (organization_id, customer_id);

CREATE TABLE work_types (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    archived_at TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    created_source TEXT NOT NULL CHECK (created_source IN ('ui', 'api', 'mcp', 'cli')),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    updated_source TEXT NOT NULL CHECK (updated_source IN ('ui', 'api', 'mcp', 'cli')),
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX work_types_active_name ON work_types (organization_id, name_key) WHERE archived_at IS NULL;

CREATE TABLE project_work_type_rules (
    organization_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    work_type_id TEXT NOT NULL,
    time_billable INTEGER NOT NULL CHECK (time_billable IN (0, 1)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (project_id, work_type_id),
    FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id),
    FOREIGN KEY (organization_id, work_type_id) REFERENCES work_types (organization_id, id)
);

CREATE TABLE routes (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL REFERENCES organizations (id),
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    origin TEXT NOT NULL,
    destination TEXT NOT NULL,
    distance_meters INTEGER NOT NULL CHECK (distance_meters BETWEEN 1 AND 2000000),
    default_project_id TEXT,
    archived_at TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id),
    created_source TEXT NOT NULL CHECK (created_source IN ('ui', 'api', 'mcp', 'cli')),
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL REFERENCES users (id),
    updated_source TEXT NOT NULL CHECK (updated_source IN ('ui', 'api', 'mcp', 'cli')),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, default_project_id) REFERENCES projects (organization_id, id)
);
CREATE UNIQUE INDEX routes_active_name ON routes (organization_id, name_key) WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE routes;
DROP TABLE project_work_type_rules;
DROP TABLE work_types;
DROP TABLE projects;
DROP TABLE customers;
ALTER TABLE organizations DROP COLUMN version;
