-- name: InsertAPIToken :exec
INSERT INTO api_tokens (id, organization_id, user_id, label, preset, token_digest, token_hint, created_at, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(user_id), sqlc.arg(label), sqlc.arg(preset),
        sqlc.arg(token_digest), sqlc.arg(token_hint), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: ListAPITokens :many
SELECT * FROM api_tokens
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id) AND revoked_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: GetAPIToken :one
SELECT * FROM api_tokens
WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id) AND revoked_at IS NULL;

-- name: CountActiveAPITokens :one
SELECT COUNT(*) FROM api_tokens
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL AND expires_at > sqlc.arg(now);

-- name: GetAPITokenByDigest :one
SELECT t.id, t.organization_id, t.user_id, t.preset, t.expires_at, t.last_used_at, t.revoked_at,
       u.username, u.display_name, u.disabled_at, m.removed_at
FROM api_tokens t
JOIN users u ON u.id = t.user_id
JOIN organization_memberships m ON m.organization_id = t.organization_id AND m.user_id = t.user_id
WHERE t.token_digest = sqlc.arg(token_digest);

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = sqlc.arg(last_used_at) WHERE id = sqlc.arg(id);

-- name: RevokeAPIToken :execrows
UPDATE api_tokens SET revoked_at = sqlc.arg(revoked_at) WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RevokeUserAPITokens :execrows
UPDATE api_tokens SET revoked_at = sqlc.arg(revoked_at) WHERE user_id = sqlc.arg(user_id) AND revoked_at IS NULL;

-- name: RevokeMemberAPITokens :execrows
UPDATE api_tokens SET revoked_at = sqlc.arg(revoked_at)
WHERE organization_id = sqlc.arg(organization_id) AND user_id = sqlc.arg(user_id) AND revoked_at IS NULL;

-- name: RevokeAllAPITokens :execrows
UPDATE api_tokens SET revoked_at = sqlc.arg(revoked_at) WHERE revoked_at IS NULL;
