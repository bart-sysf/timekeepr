-- name: InsertSession :exec
INSERT INTO sessions (id, token_digest, user_id, created_at, last_seen_at, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(token_digest), sqlc.arg(user_id), sqlc.arg(created_at), sqlc.arg(last_seen_at), sqlc.arg(expires_at));

-- name: GetSessionByDigest :one
SELECT s.id, s.user_id, s.created_at, s.last_seen_at, s.expires_at, s.revoked_at,
       u.username, u.display_name, u.disabled_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_digest = sqlc.arg(token_digest);

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = sqlc.arg(last_seen_at) WHERE id = sqlc.arg(id);

-- name: RevokeSession :execrows
UPDATE sessions SET revoked_at = sqlc.arg(revoked_at) WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RevokeSessionByDigest :execrows
UPDATE sessions SET revoked_at = sqlc.arg(revoked_at) WHERE token_digest = sqlc.arg(token_digest) AND revoked_at IS NULL;

-- name: RevokeUserSessions :execrows
UPDATE sessions SET revoked_at = sqlc.arg(revoked_at) WHERE user_id = sqlc.arg(user_id) AND revoked_at IS NULL;

-- name: DeleteStaleSessions :exec
DELETE FROM sessions WHERE expires_at < sqlc.arg(now) OR (revoked_at IS NOT NULL AND revoked_at < sqlc.arg(revoked_before));

-- name: RevokeAllSessions :execrows
UPDATE sessions SET revoked_at = sqlc.arg(revoked_at) WHERE revoked_at IS NULL;
