-- name: GetMembership :one
SELECT organization_id, user_id, created_at, removed_at FROM organization_memberships
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id);

-- name: InsertMembership :exec
INSERT INTO organization_memberships (organization_id, user_id, created_at)
VALUES (sqlc.arg(organization_id), sqlc.arg(user_id), sqlc.arg(created_at));

-- name: SetMembershipRemovedAt :exec
UPDATE organization_memberships SET removed_at = sqlc.arg(removed_at)
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id);

-- name: ListMembershipStates :many
SELECT user_id, removed_at FROM organization_memberships WHERE organization_id = sqlc.arg(organization_id);
