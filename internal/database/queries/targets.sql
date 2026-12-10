-- Annual hours targets, with the registered minutes of each target's calendar year.

-- name: ListAnnualHoursTargets :many
SELECT t.user_id, u.display_name, m.removed_at, t.year, t.target_minutes,
       CAST(COALESCE((SELECT SUM(e.duration_minutes) FROM time_entries e
            WHERE e.organization_id = t.organization_id AND e.user_id = t.user_id AND e.deleted_at IS NULL
              AND e.work_date BETWEEN printf('%04d-01-01', t.year) AND printf('%04d-12-31', t.year)), 0) AS INTEGER) AS actual_minutes
FROM annual_hours_targets t
JOIN users u ON u.id = t.user_id
JOIN organization_memberships m ON m.organization_id = t.organization_id AND m.user_id = t.user_id
WHERE t.organization_id = sqlc.arg(organization_id) AND t.year = sqlc.arg(year)
  AND (sqlc.narg(user_id) IS NULL OR t.user_id = sqlc.narg(user_id));

-- name: GetAnnualHoursTarget :one
SELECT target_minutes FROM annual_hours_targets
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id) AND year = sqlc.arg(year);

-- name: UpsertAnnualHoursTarget :exec
INSERT INTO annual_hours_targets (organization_id, user_id, year, target_minutes, created_at, created_by, updated_at, updated_by)
VALUES (sqlc.arg(organization_id), sqlc.arg(user_id), sqlc.arg(year), sqlc.arg(target_minutes), sqlc.arg(created_at), sqlc.arg(created_by),
        sqlc.arg(updated_at), sqlc.arg(updated_by))
ON CONFLICT (organization_id, user_id, year) DO UPDATE SET target_minutes = excluded.target_minutes, updated_at = excluded.updated_at, updated_by = excluded.updated_by;

-- name: DeleteAnnualHoursTarget :exec
DELETE FROM annual_hours_targets
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id) AND year = sqlc.arg(year);
