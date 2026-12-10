-- name: CountOrganizationData :one
SELECT
  (SELECT COUNT(*) FROM customers c WHERE c.organization_id = o.id) AS customers,
  (SELECT COUNT(*) FROM projects p WHERE p.organization_id = o.id) AS projects,
  (SELECT COUNT(*) FROM work_types w WHERE w.organization_id = o.id) AS work_types,
  (SELECT COUNT(*) FROM routes r WHERE r.organization_id = o.id) AS routes,
  (SELECT COUNT(*) FROM time_entries t WHERE t.organization_id = o.id) AS time_entries,
  (SELECT COUNT(*) FROM mileage_entries e WHERE e.organization_id = o.id) AS mileage_entries,
  (SELECT COUNT(*) FROM organization_memberships m WHERE m.organization_id = o.id) AS memberships,
  (SELECT COUNT(*) FROM api_tokens k WHERE k.organization_id = o.id) AS api_tokens,
  (SELECT COUNT(*) FROM annual_hours_targets h WHERE h.organization_id = o.id) AS annual_hours_targets,
  (SELECT COUNT(*) FROM audit_events a WHERE a.organization_id = o.id) AS audit_events
FROM organizations o
WHERE o.id = sqlc.arg(organization_id);

-- name: PurgeIdempotencyKeys :exec
DELETE FROM idempotency_keys WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeTimeEntries :exec
DELETE FROM time_entries WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeMileageEntries :exec
DELETE FROM mileage_entries WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeProjectWorkTypeRules :exec
DELETE FROM project_work_type_rules WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeRoutes :exec
DELETE FROM routes WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeProjects :exec
DELETE FROM projects WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeWorkTypes :exec
DELETE FROM work_types WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeCustomers :exec
DELETE FROM customers WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeAPITokens :exec
DELETE FROM api_tokens WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeAnnualHoursTargets :exec
DELETE FROM annual_hours_targets WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeMemberships :exec
DELETE FROM organization_memberships WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeAuditEvents :exec
DELETE FROM audit_events WHERE organization_id = sqlc.arg(organization_id);

-- name: PurgeOrganization :exec
DELETE FROM organizations WHERE id = sqlc.arg(organization_id);
