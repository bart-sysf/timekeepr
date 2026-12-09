-- Every SELECT, UPDATE and DELETE here filters by organization_id.

-- name: GetOrganizationByID :one
SELECT id, name, slug, timezone, archived_at, version FROM organizations WHERE id = sqlc.arg(id);

-- name: UpdateOrganizationTimezone :exec
UPDATE organizations SET timezone = sqlc.arg(timezone), version = version + 1, updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- Customers

-- name: InsertCustomer :exec
INSERT INTO customers (id, organization_id, name, name_key, notes, created_at, created_by, created_source, updated_at, updated_by, updated_source)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(name), sqlc.arg(name_key), sqlc.arg(notes),
        sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source));

-- name: GetCustomer :one
SELECT c.id, c.name, c.notes, c.archived_at, c.version, c.created_at, c.updated_at,
       (SELECT COUNT(*) FROM projects p WHERE p.organization_id = c.organization_id AND p.customer_id = c.id AND p.archived_at IS NULL) AS active_project_count
FROM customers c
WHERE c.organization_id = sqlc.arg(organization_id) AND c.id = sqlc.arg(id);

-- name: ListCustomers :many
SELECT c.id, c.name, c.notes, c.archived_at, c.version, c.created_at, c.updated_at,
       (SELECT COUNT(*) FROM projects p WHERE p.organization_id = c.organization_id AND p.customer_id = c.id AND p.archived_at IS NULL) AS active_project_count
FROM customers c
WHERE c.organization_id = sqlc.arg(organization_id)
  AND (sqlc.arg(status) = 'all'
       OR (sqlc.arg(status) = 'active' AND c.archived_at IS NULL)
       OR (sqlc.arg(status) = 'archived' AND c.archived_at IS NOT NULL))
ORDER BY c.name_key, c.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: UpdateCustomer :exec
UPDATE customers SET name = sqlc.arg(name), name_key = sqlc.arg(name_key), notes = sqlc.arg(notes),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetCustomerArchivedAt :exec
UPDATE customers SET archived_at = sqlc.arg(archived_at),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: ListActiveProjectIDsForCustomer :many
SELECT id FROM projects
WHERE organization_id = sqlc.arg(organization_id) AND customer_id = sqlc.arg(customer_id) AND archived_at IS NULL
ORDER BY id;

-- Projects

-- name: InsertProject :exec
INSERT INTO projects (id, organization_id, customer_id, name, name_key, notes, time_billable_default, mileage_billable_default,
                      created_at, created_by, created_source, updated_at, updated_by, updated_source)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(customer_id), sqlc.arg(name), sqlc.arg(name_key), sqlc.arg(notes),
        sqlc.arg(time_billable_default), sqlc.arg(mileage_billable_default),
        sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source));

-- name: GetProject :one
SELECT p.id, p.customer_id, p.name, p.notes, p.time_billable_default, p.mileage_billable_default, p.archived_at, p.version,
       p.created_at, p.updated_at, c.name AS customer_name, c.archived_at AS customer_archived_at
FROM projects p
LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
WHERE p.organization_id = sqlc.arg(organization_id) AND p.id = sqlc.arg(id);

-- name: ListProjects :many
SELECT p.id, p.customer_id, p.name, p.notes, p.time_billable_default, p.mileage_billable_default, p.archived_at, p.version,
       p.created_at, p.updated_at, c.name AS customer_name, c.archived_at AS customer_archived_at
FROM projects p
LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
WHERE p.organization_id = sqlc.arg(organization_id)
  AND (sqlc.arg(status) = 'all'
       OR (sqlc.arg(status) = 'active' AND p.archived_at IS NULL)
       OR (sqlc.arg(status) = 'archived' AND p.archived_at IS NOT NULL))
  AND (sqlc.arg(customer_filter) = ''
       OR (sqlc.arg(customer_filter) = 'none' AND p.customer_id IS NULL)
       OR p.customer_id = sqlc.arg(customer_filter))
ORDER BY p.name_key, p.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: UpdateProject :exec
UPDATE projects SET customer_id = sqlc.arg(customer_id), name = sqlc.arg(name), name_key = sqlc.arg(name_key), notes = sqlc.arg(notes),
       time_billable_default = sqlc.arg(time_billable_default), mileage_billable_default = sqlc.arg(mileage_billable_default),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetProjectArchivedAt :exec
UPDATE projects SET archived_at = sqlc.arg(archived_at),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: BumpProjectVersion :exec
UPDATE projects SET version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- Work types

-- name: InsertWorkType :exec
INSERT INTO work_types (id, organization_id, name, name_key, description, created_at, created_by, created_source, updated_at, updated_by, updated_source)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(name), sqlc.arg(name_key), sqlc.arg(description),
        sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source));

-- name: GetWorkType :one
SELECT id, name, description, archived_at, version, created_at, updated_at
FROM work_types WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: ListWorkTypes :many
SELECT id, name, description, archived_at, version, created_at, updated_at
FROM work_types
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.arg(status) = 'all'
       OR (sqlc.arg(status) = 'active' AND archived_at IS NULL)
       OR (sqlc.arg(status) = 'archived' AND archived_at IS NOT NULL))
ORDER BY name_key, id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: UpdateWorkType :exec
UPDATE work_types SET name = sqlc.arg(name), name_key = sqlc.arg(name_key), description = sqlc.arg(description),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetWorkTypeArchivedAt :exec
UPDATE work_types SET archived_at = sqlc.arg(archived_at),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- Project work-type rules

-- name: ListProjectRules :many
SELECT w.id, w.name, w.archived_at, r.time_billable AS override
FROM work_types w
LEFT JOIN project_work_type_rules r
       ON r.organization_id = w.organization_id AND r.work_type_id = w.id AND r.project_id = sqlc.arg(project_id)
WHERE w.organization_id = sqlc.arg(organization_id) AND (w.archived_at IS NULL OR r.work_type_id IS NOT NULL)
ORDER BY w.name_key, w.id;

-- name: GetProjectRule :one
SELECT time_billable FROM project_work_type_rules
WHERE organization_id = sqlc.arg(organization_id) AND project_id = sqlc.arg(project_id) AND work_type_id = sqlc.arg(work_type_id);

-- name: UpsertProjectRule :exec
INSERT INTO project_work_type_rules (organization_id, project_id, work_type_id, time_billable, created_at, updated_at)
VALUES (sqlc.arg(organization_id), sqlc.arg(project_id), sqlc.arg(work_type_id), sqlc.arg(time_billable), sqlc.arg(at), sqlc.arg(at))
ON CONFLICT (project_id, work_type_id) DO UPDATE SET time_billable = excluded.time_billable, updated_at = excluded.updated_at;

-- name: DeleteProjectRule :exec
DELETE FROM project_work_type_rules
WHERE organization_id = sqlc.arg(organization_id) AND project_id = sqlc.arg(project_id) AND work_type_id = sqlc.arg(work_type_id);

-- Routes

-- name: InsertRoute :exec
INSERT INTO routes (id, organization_id, name, name_key, origin, destination, distance_meters, default_project_id,
                    created_at, created_by, created_source, updated_at, updated_by, updated_source)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(name), sqlc.arg(name_key), sqlc.arg(origin), sqlc.arg(destination),
        sqlc.arg(distance_meters), sqlc.arg(default_project_id),
        sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source));

-- name: GetRoute :one
SELECT r.id, r.name, r.origin, r.destination, r.distance_meters, r.default_project_id, r.archived_at, r.version,
       r.created_at, r.updated_at, p.name AS project_name, p.archived_at AS project_archived_at
FROM routes r
LEFT JOIN projects p ON p.organization_id = r.organization_id AND p.id = r.default_project_id
WHERE r.organization_id = sqlc.arg(organization_id) AND r.id = sqlc.arg(id);

-- name: ListRoutes :many
SELECT r.id, r.name, r.origin, r.destination, r.distance_meters, r.default_project_id, r.archived_at, r.version,
       r.created_at, r.updated_at, p.name AS project_name, p.archived_at AS project_archived_at
FROM routes r
LEFT JOIN projects p ON p.organization_id = r.organization_id AND p.id = r.default_project_id
WHERE r.organization_id = sqlc.arg(organization_id)
  AND (sqlc.arg(status) = 'all'
       OR (sqlc.arg(status) = 'active' AND r.archived_at IS NULL)
       OR (sqlc.arg(status) = 'archived' AND r.archived_at IS NOT NULL))
ORDER BY r.name_key, r.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: UpdateRoute :exec
UPDATE routes SET name = sqlc.arg(name), name_key = sqlc.arg(name_key), origin = sqlc.arg(origin), destination = sqlc.arg(destination),
       distance_meters = sqlc.arg(distance_meters), default_project_id = sqlc.arg(default_project_id),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetRouteArchivedAt :exec
UPDATE routes SET archived_at = sqlc.arg(archived_at),
       version = version + 1, updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);
