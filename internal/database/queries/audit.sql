-- name: InsertAuditEvent :exec
INSERT INTO audit_events (id, occurred_at, organization_id, actor_kind, actor_user_id, source, action, resource_type, resource_id, changes, token_id)
VALUES (sqlc.arg(id), sqlc.arg(occurred_at), sqlc.arg(organization_id), sqlc.arg(actor_kind), sqlc.arg(actor_user_id),
        sqlc.arg(source), sqlc.arg(action), sqlc.arg(resource_type), sqlc.arg(resource_id), sqlc.arg(changes), sqlc.arg(token_id));
