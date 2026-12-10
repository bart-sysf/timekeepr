-- +goose Up
CREATE TABLE api_tokens (
    id TEXT PRIMARY KEY,
    organization_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    label TEXT NOT NULL,
    preset TEXT NOT NULL CHECK (preset IN ('agent', 'agent-reports')),
    token_digest TEXT NOT NULL UNIQUE,
    token_hint TEXT NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at TEXT,
    FOREIGN KEY (organization_id, user_id) REFERENCES organization_memberships (organization_id, user_id)
);
CREATE INDEX api_tokens_owner ON api_tokens (organization_id, user_id);
ALTER TABLE audit_events ADD COLUMN token_id TEXT REFERENCES api_tokens (id);

-- +goose Down
ALTER TABLE audit_events DROP COLUMN token_id;
DROP INDEX api_tokens_owner;
DROP TABLE api_tokens;
