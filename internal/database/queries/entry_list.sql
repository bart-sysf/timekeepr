-- The unified entry list: time and mileage rows with the same filters. The CSV
-- export reads the same query. Columns that a kind lacks are empty or zero.

-- name: ListEntries :many
SELECT x.kind, x.id, x.user_id, x.user_name, x.project_id, x.project_name, x.project_archived_at, x.customer_id, x.customer_name, x.customer_archived_at, x.work_type_id, x.work_type_name, x.work_type_archived_at, x.work_date, x.duration_minutes, x.start_time, x.end_time, x.end_next_day, x.timezone, x.description, x.distance_meters, x.origin, x.destination, x.return_trip, x.purpose, x.billable_override, x.is_billable, x.processed_at, x.deleted_at, x.version, x.created_at, x.created_source, x.updated_at,
       -- sqlc does not bind parameters in ORDER BY, so the ascending key is a column. It is empty for descending order.
       CASE WHEN CAST(sqlc.arg(ascending) AS INTEGER) = 1 THEN x.work_date || x.created_at || x.id ELSE '' END AS sort_asc
FROM (
    SELECT 'time' AS kind, e.id, e.user_id, u.display_name AS user_name, e.project_id, p.name AS project_name, p.archived_at AS project_archived_at,
           p.customer_id, c.name AS customer_name, c.archived_at AS customer_archived_at,
           e.work_type_id, w.name AS work_type_name, w.archived_at AS work_type_archived_at,
           e.work_date, e.duration_minutes, e.start_time, e.end_time, e.end_next_day, e.timezone, e.description,
           0 AS distance_meters, '' AS origin, '' AS destination, 0 AS return_trip, '' AS purpose,
           e.billable_override, e.is_billable, e.processed_at, e.deleted_at, e.version, e.created_at, e.created_source, e.updated_at
    FROM time_entries e
    JOIN users u ON u.id = e.user_id
    JOIN projects p ON p.organization_id = e.organization_id AND p.id = e.project_id
    JOIN work_types w ON w.organization_id = e.organization_id AND w.id = e.work_type_id
    LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
    WHERE e.organization_id = sqlc.arg(organization_id) AND e.deleted_at IS NULL
      AND (sqlc.narg(kind) IS NULL OR sqlc.narg(kind) = 'time')
      AND (sqlc.narg(date_from) IS NULL OR e.work_date >= sqlc.narg(date_from))
      AND (sqlc.narg(date_to) IS NULL OR e.work_date <= sqlc.narg(date_to))
      AND (sqlc.narg(user_id) IS NULL OR e.user_id = sqlc.narg(user_id))
      AND (sqlc.narg(customer) IS NULL OR (sqlc.narg(customer) = 'none' AND p.customer_id IS NULL) OR p.customer_id = sqlc.narg(customer))
      AND (sqlc.narg(project_id) IS NULL OR e.project_id = sqlc.narg(project_id))
      AND (sqlc.narg(work_type_id) IS NULL OR e.work_type_id = sqlc.narg(work_type_id))
      AND (sqlc.narg(state) IS NULL OR (sqlc.narg(state) = 'billable' AND e.is_billable = 1) OR CASE WHEN e.is_billable = 0 THEN 'non_billable' WHEN e.processed_at IS NULL THEN 'unprocessed' ELSE 'processed' END = sqlc.narg(state))
      AND (sqlc.narg(search) IS NULL OR instr(e.search_key, sqlc.narg(search)) > 0 OR instr(p.name_key, sqlc.narg(search)) > 0
           OR instr(COALESCE(c.name_key, ''), sqlc.narg(search)) > 0)
    UNION ALL
    SELECT 'mileage' AS kind, e.id, e.user_id, u.display_name AS user_name, e.project_id, p.name AS project_name, p.archived_at AS project_archived_at,
           p.customer_id, c.name AS customer_name, c.archived_at AS customer_archived_at,
           '' AS work_type_id, '' AS work_type_name, NULL AS work_type_archived_at,
           e.work_date, 0 AS duration_minutes, NULL AS start_time, NULL AS end_time, NULL AS end_next_day, NULL AS timezone, '' AS description,
           e.distance_meters, e.origin, e.destination, e.return_trip, e.purpose,
           e.billable_override, e.is_billable, e.processed_at, e.deleted_at, e.version, e.created_at, e.created_source, e.updated_at
    FROM mileage_entries e
    JOIN users u ON u.id = e.user_id
    JOIN projects p ON p.organization_id = e.organization_id AND p.id = e.project_id
    LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
    WHERE e.organization_id = sqlc.arg(organization_id) AND e.deleted_at IS NULL
      AND (sqlc.narg(kind) IS NULL OR sqlc.narg(kind) = 'mileage')
      AND (sqlc.narg(date_from) IS NULL OR e.work_date >= sqlc.narg(date_from))
      AND (sqlc.narg(date_to) IS NULL OR e.work_date <= sqlc.narg(date_to))
      AND (sqlc.narg(user_id) IS NULL OR e.user_id = sqlc.narg(user_id))
      AND (sqlc.narg(customer) IS NULL OR (sqlc.narg(customer) = 'none' AND p.customer_id IS NULL) OR p.customer_id = sqlc.narg(customer))
      AND (sqlc.narg(project_id) IS NULL OR e.project_id = sqlc.narg(project_id))
      AND sqlc.narg(work_type_id) IS NULL
      AND (sqlc.narg(state) IS NULL OR (sqlc.narg(state) = 'billable' AND e.is_billable = 1) OR CASE WHEN e.is_billable = 0 THEN 'non_billable' WHEN e.processed_at IS NULL THEN 'unprocessed' ELSE 'processed' END = sqlc.narg(state))
      AND (sqlc.narg(search) IS NULL OR instr(e.search_key, sqlc.narg(search)) > 0 OR instr(p.name_key, sqlc.narg(search)) > 0
           OR instr(COALESCE(c.name_key, ''), sqlc.narg(search)) > 0)
) x
ORDER BY sort_asc, x.work_date DESC, x.created_at DESC, x.id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: EntryTotals :one
SELECT COUNT(*) AS total_count,
       CAST(COALESCE(SUM(x.duration_minutes), 0) AS INTEGER) AS time_minutes,
       CAST(COALESCE(SUM(x.distance_meters), 0) AS INTEGER) AS mileage_meters
FROM (
    SELECT e.duration_minutes, 0 AS distance_meters
    FROM time_entries e
    JOIN users u ON u.id = e.user_id
    JOIN projects p ON p.organization_id = e.organization_id AND p.id = e.project_id
    JOIN work_types w ON w.organization_id = e.organization_id AND w.id = e.work_type_id
    LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
    WHERE e.organization_id = sqlc.arg(organization_id) AND e.deleted_at IS NULL
      AND (sqlc.narg(kind) IS NULL OR sqlc.narg(kind) = 'time')
      AND (sqlc.narg(date_from) IS NULL OR e.work_date >= sqlc.narg(date_from))
      AND (sqlc.narg(date_to) IS NULL OR e.work_date <= sqlc.narg(date_to))
      AND (sqlc.narg(user_id) IS NULL OR e.user_id = sqlc.narg(user_id))
      AND (sqlc.narg(customer) IS NULL OR (sqlc.narg(customer) = 'none' AND p.customer_id IS NULL) OR p.customer_id = sqlc.narg(customer))
      AND (sqlc.narg(project_id) IS NULL OR e.project_id = sqlc.narg(project_id))
      AND (sqlc.narg(work_type_id) IS NULL OR e.work_type_id = sqlc.narg(work_type_id))
      AND (sqlc.narg(state) IS NULL OR (sqlc.narg(state) = 'billable' AND e.is_billable = 1) OR CASE WHEN e.is_billable = 0 THEN 'non_billable' WHEN e.processed_at IS NULL THEN 'unprocessed' ELSE 'processed' END = sqlc.narg(state))
      AND (sqlc.narg(search) IS NULL OR instr(e.search_key, sqlc.narg(search)) > 0 OR instr(p.name_key, sqlc.narg(search)) > 0
           OR instr(COALESCE(c.name_key, ''), sqlc.narg(search)) > 0)
    UNION ALL
    SELECT 0 AS duration_minutes, e.distance_meters
    FROM mileage_entries e
    JOIN users u ON u.id = e.user_id
    JOIN projects p ON p.organization_id = e.organization_id AND p.id = e.project_id
    LEFT JOIN customers c ON c.organization_id = p.organization_id AND c.id = p.customer_id
    WHERE e.organization_id = sqlc.arg(organization_id) AND e.deleted_at IS NULL
      AND (sqlc.narg(kind) IS NULL OR sqlc.narg(kind) = 'mileage')
      AND (sqlc.narg(date_from) IS NULL OR e.work_date >= sqlc.narg(date_from))
      AND (sqlc.narg(date_to) IS NULL OR e.work_date <= sqlc.narg(date_to))
      AND (sqlc.narg(user_id) IS NULL OR e.user_id = sqlc.narg(user_id))
      AND (sqlc.narg(customer) IS NULL OR (sqlc.narg(customer) = 'none' AND p.customer_id IS NULL) OR p.customer_id = sqlc.narg(customer))
      AND (sqlc.narg(project_id) IS NULL OR e.project_id = sqlc.narg(project_id))
      AND sqlc.narg(work_type_id) IS NULL
      AND (sqlc.narg(state) IS NULL OR (sqlc.narg(state) = 'billable' AND e.is_billable = 1) OR CASE WHEN e.is_billable = 0 THEN 'non_billable' WHEN e.processed_at IS NULL THEN 'unprocessed' ELSE 'processed' END = sqlc.narg(state))
      AND (sqlc.narg(search) IS NULL OR instr(e.search_key, sqlc.narg(search)) > 0 OR instr(p.name_key, sqlc.narg(search)) > 0
           OR instr(COALESCE(c.name_key, ''), sqlc.narg(search)) > 0)
) x;
