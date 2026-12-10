-- Every statement filters by organization_id. Reads include deleted entries;
-- the service decides whether a deleted entry is visible.

-- name: InsertTimeEntry :exec
INSERT INTO time_entries (id, organization_id, user_id, project_id, work_type_id, work_date, duration_minutes,
                          start_time, end_time, end_next_day, timezone, description, search_key, billable_override, is_billable,
                          created_at, created_by, created_source, updated_at, updated_by, updated_source)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(user_id), sqlc.arg(project_id), sqlc.arg(work_type_id), sqlc.arg(work_date),
        sqlc.arg(duration_minutes), sqlc.arg(start_time), sqlc.arg(end_time), sqlc.arg(end_next_day), sqlc.arg(timezone),
        sqlc.arg(description), sqlc.arg(search_key), sqlc.arg(billable_override), sqlc.arg(is_billable),
        sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source));

-- name: GetTimeEntry :one
SELECT e.id, e.user_id, u.display_name AS user_name, e.project_id, p.name AS project_name, p.archived_at AS project_archived_at,
       p.customer_id, c.name AS customer_name, c.archived_at AS customer_archived_at,
       e.work_type_id, w.name AS work_type_name, w.archived_at AS work_type_archived_at,
       e.work_date, e.duration_minutes, e.start_time, e.end_time, e.end_next_day, e.timezone, e.description,
       e.billable_override, e.is_billable, e.processed_at, e.processed_by, e.deleted_at, e.version, e.created_at, e.created_source, e.updated_at
FROM time_entries e
JOIN users u ON u.id = e.user_id
JOIN projects p ON p.organization_id = e.organization_id AND p.id = e.project_id
JOIN work_types w ON w.organization_id = e.organization_id AND w.id = e.work_type_id
LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
WHERE e.organization_id = sqlc.arg(organization_id) AND e.id = sqlc.arg(id);

-- name: UpdateTimeEntry :exec
UPDATE time_entries SET user_id = sqlc.arg(user_id), project_id = sqlc.arg(project_id), work_type_id = sqlc.arg(work_type_id),
       work_date = sqlc.arg(work_date), duration_minutes = sqlc.arg(duration_minutes), start_time = sqlc.arg(start_time),
       end_time = sqlc.arg(end_time), end_next_day = sqlc.arg(end_next_day), timezone = sqlc.arg(timezone),
       description = sqlc.arg(description), search_key = sqlc.arg(search_key), billable_override = sqlc.arg(billable_override),
       is_billable = sqlc.arg(is_billable), version = version + 1,
       updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetTimeEntryDeleted :exec
UPDATE time_entries SET deleted_at = sqlc.arg(deleted_at), deleted_by = sqlc.arg(deleted_by), version = version + 1,
       updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetTimeEntryProcessed :exec
UPDATE time_entries SET processed_at = sqlc.narg(processed_at), processed_by = sqlc.narg(processed_by), version = version + 1,
       updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: InsertMileageEntry :exec
INSERT INTO mileage_entries (id, organization_id, user_id, project_id, work_date, distance_meters, origin, destination,
                             return_trip, purpose, search_key, billable_override, is_billable,
                             created_at, created_by, created_source, updated_at, updated_by, updated_source)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(user_id), sqlc.arg(project_id), sqlc.arg(work_date),
        sqlc.arg(distance_meters), sqlc.arg(origin), sqlc.arg(destination), sqlc.arg(return_trip), sqlc.arg(purpose),
        sqlc.arg(search_key), sqlc.arg(billable_override), sqlc.arg(is_billable),
        sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source), sqlc.arg(at), sqlc.arg(actor), sqlc.arg(source));

-- name: GetMileageEntry :one
SELECT e.id, e.user_id, u.display_name AS user_name, e.project_id, p.name AS project_name, p.archived_at AS project_archived_at,
       p.customer_id, c.name AS customer_name, c.archived_at AS customer_archived_at,
       e.work_date, e.distance_meters, e.origin, e.destination, e.return_trip, e.purpose,
       e.billable_override, e.is_billable, e.processed_at, e.processed_by, e.deleted_at, e.version, e.created_at, e.created_source, e.updated_at
FROM mileage_entries e
JOIN users u ON u.id = e.user_id
JOIN projects p ON p.organization_id = e.organization_id AND p.id = e.project_id
LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
WHERE e.organization_id = sqlc.arg(organization_id) AND e.id = sqlc.arg(id);

-- name: UpdateMileageEntry :exec
UPDATE mileage_entries SET user_id = sqlc.arg(user_id), project_id = sqlc.arg(project_id), work_date = sqlc.arg(work_date),
       distance_meters = sqlc.arg(distance_meters), origin = sqlc.arg(origin), destination = sqlc.arg(destination),
       return_trip = sqlc.arg(return_trip), purpose = sqlc.arg(purpose), search_key = sqlc.arg(search_key),
       billable_override = sqlc.arg(billable_override), is_billable = sqlc.arg(is_billable), version = version + 1,
       updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetMileageEntryDeleted :exec
UPDATE mileage_entries SET deleted_at = sqlc.arg(deleted_at), deleted_by = sqlc.arg(deleted_by), version = version + 1,
       updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: SetMileageEntryProcessed :exec
UPDATE mileage_entries SET processed_at = sqlc.narg(processed_at), processed_by = sqlc.narg(processed_by), version = version + 1,
       updated_at = sqlc.arg(at), updated_by = sqlc.arg(actor), updated_source = sqlc.arg(source)
WHERE organization_id = sqlc.arg(organization_id) AND id = sqlc.arg(id);

-- name: CountProjectEntries :one
SELECT (SELECT COUNT(*) FROM time_entries t WHERE t.organization_id = sqlc.arg(organization_id) AND t.project_id = sqlc.arg(project_id))
     + (SELECT COUNT(*) FROM mileage_entries m WHERE m.organization_id = sqlc.arg(organization_id) AND m.project_id = sqlc.arg(project_id)) AS total;

-- name: GetEntryMember :one
SELECT m.removed_at, u.disabled_at FROM organization_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.organization_id = sqlc.arg(organization_id) AND m.user_id = sqlc.arg(user_id);

-- name: GetWeekMember :one
SELECT u.id, u.display_name, u.disabled_at FROM organization_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.organization_id = sqlc.arg(organization_id) AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL;

-- name: ListResourceAuditEvents :many
SELECT a.occurred_at, a.action, a.actor_kind, a.actor_user_id, u.display_name AS actor_name, a.source, a.changes
FROM audit_events a
LEFT JOIN users u ON u.id = a.actor_user_id
WHERE a.organization_id = sqlc.arg(organization_id) AND a.resource_type = sqlc.arg(resource_type) AND a.resource_id = sqlc.arg(resource_id)
ORDER BY a.occurred_at, a.id;
