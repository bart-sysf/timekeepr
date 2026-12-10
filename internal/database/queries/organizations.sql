-- name: CreateOrganization :exec
INSERT INTO organizations (id, name, slug, timezone, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(slug), sqlc.arg(timezone), sqlc.arg(created_at), sqlc.arg(updated_at));

-- name: GetOrganizationBySlug :one
SELECT * FROM organizations WHERE slug = sqlc.arg(slug);

-- name: ListOrganizationsWithCounts :many
SELECT o.id, o.name, o.slug, o.timezone, o.archived_at,
       (SELECT COUNT(*) FROM organization_memberships m WHERE m.organization_id = o.id AND m.removed_at IS NULL) AS members
FROM organizations o
ORDER BY o.slug;

-- name: SetOrganizationArchivedAt :exec
UPDATE organizations SET archived_at = sqlc.arg(archived_at), version = version + 1, updated_at = sqlc.arg(updated_at) WHERE id = sqlc.arg(id);

-- name: ListOrganizationsForUser :many
SELECT o.id, o.name, o.slug, o.timezone, o.archived_at, o.version
FROM organizations o
JOIN organization_memberships m ON m.organization_id = o.id
WHERE m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL
ORDER BY o.name, o.slug;

-- name: GetOrganizationForMember :one
SELECT o.id, o.name, o.slug, o.timezone, o.archived_at, o.version
FROM organizations o
JOIN organization_memberships m ON m.organization_id = o.id
WHERE o.id = sqlc.arg(organization_id) AND m.user_id = sqlc.arg(user_id) AND m.removed_at IS NULL;

-- name: ListMembersForAPI :many
SELECT u.id, u.username, u.display_name, u.disabled_at
FROM users u
JOIN organization_memberships m ON m.user_id = u.id
WHERE m.organization_id = sqlc.arg(organization_id) AND m.removed_at IS NULL
ORDER BY u.display_name, u.username;

-- name: ListMembersWithRemovedForAPI :many
SELECT u.id, u.username, u.display_name, u.disabled_at, m.removed_at
FROM users u
JOIN organization_memberships m ON m.user_id = u.id
WHERE m.organization_id = sqlc.arg(organization_id)
ORDER BY u.display_name, u.username;

-- name: ListMembersForCLI :many
SELECT u.username, u.display_name, u.disabled_at
FROM users u
JOIN organization_memberships m ON m.user_id = u.id
WHERE m.organization_id = sqlc.arg(organization_id) AND m.removed_at IS NULL
ORDER BY u.username;
