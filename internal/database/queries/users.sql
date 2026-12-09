-- name: CreateUser :exec
INSERT INTO users (id, username, display_name, password_hash, is_owner, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(username), sqlc.arg(display_name), sqlc.arg(password_hash), sqlc.arg(is_owner),
        sqlc.arg(created_at), sqlc.arg(updated_at));

-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = sqlc.arg(username);

-- name: GetUserByID :one
SELECT * FROM users WHERE id = sqlc.arg(id);

-- name: GetOwnerUsername :one
SELECT username FROM users WHERE is_owner = 1;

-- name: ListUsers :many
SELECT id, username, display_name, is_owner, disabled_at FROM users ORDER BY username;

-- name: ListActiveMembershipSlugs :many
SELECT m.user_id, o.slug
FROM organization_memberships m
JOIN organizations o ON o.id = m.organization_id
WHERE m.removed_at IS NULL
ORDER BY o.slug;

-- name: SetPasswordHash :exec
UPDATE users SET password_hash = sqlc.arg(password_hash), updated_at = sqlc.arg(updated_at) WHERE id = sqlc.arg(id);

-- name: SetDisabledAt :exec
UPDATE users SET disabled_at = sqlc.arg(disabled_at), updated_at = sqlc.arg(updated_at) WHERE id = sqlc.arg(id);

-- name: SetPreferences :exec
UPDATE users SET language = sqlc.arg(language), theme = sqlc.arg(theme), updated_at = sqlc.arg(updated_at) WHERE id = sqlc.arg(id);

-- name: DeleteUser :exec
DELETE FROM users WHERE id = sqlc.arg(id);

-- name: CountUserMemberships :one
SELECT COUNT(*) FROM organization_memberships WHERE user_id = sqlc.arg(uid);

-- name: CountUserSessions :one
SELECT COUNT(*) FROM sessions WHERE user_id = sqlc.arg(uid);

-- name: CountUserAuditEvents :one
SELECT COUNT(*) FROM audit_events WHERE actor_user_id = sqlc.arg(uid);
