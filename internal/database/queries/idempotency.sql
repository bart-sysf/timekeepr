-- Every statement filters by organization_id.

-- name: GetIdempotencyKey :one
SELECT request_digest, response_status, response_body FROM idempotency_keys
WHERE organization_id = sqlc.arg(organization_id) AND principal = sqlc.arg(principal)
  AND operation = sqlc.arg(operation) AND idempotency_key = sqlc.arg(idempotency_key)
  AND created_at >= sqlc.arg(cutoff);

-- name: DeleteExpiredIdempotencyKeys :exec
DELETE FROM idempotency_keys WHERE organization_id = sqlc.arg(organization_id) AND created_at < sqlc.arg(cutoff);

-- name: InsertIdempotencyKey :exec
INSERT INTO idempotency_keys (organization_id, principal, operation, idempotency_key, request_digest, response_status, response_body, created_at)
VALUES (sqlc.arg(organization_id), sqlc.arg(principal), sqlc.arg(operation), sqlc.arg(idempotency_key),
        sqlc.arg(request_digest), sqlc.arg(response_status), sqlc.arg(response_body), sqlc.arg(created_at));
