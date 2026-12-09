// Package audit records security and administration events in the
// append-only audit_events table, in the same transaction as the change.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// Actor kinds.
const (
	ActorUser      = "user"
	ActorOperator  = "operator"
	ActorAnonymous = "anonymous"
)

// Sources.
const (
	SourceUI  = "ui"
	SourceAPI = "api"
	SourceMCP = "mcp"
	SourceCLI = "cli"
)

// Actions.
const (
	InstanceOwnerCreated  = "instance.owner_created"
	UserCreated           = "user.created"
	UserPasswordSet       = "user.password_set"
	UserDisabled          = "user.disabled"
	UserEnabled           = "user.enabled"
	UserDeleted           = "user.deleted"
	OrganizationCreated   = "organization.created"
	OrganizationArchived  = "organization.archived"
	OrganizationRestored  = "organization.restored"
	MembershipAdded       = "membership.added"
	MembershipRemoved     = "membership.removed"
	SessionLoginSucceeded = "session.login_succeeded"
	SessionLoginFailed    = "session.login_failed"
	SessionLogout         = "session.logout"
)

// Event is one audit row. Never put secrets in Changes.
type Event struct {
	OrganizationID *string
	ActorUserID    *string
	ActorKind      string
	Source         string
	Action         string
	ResourceType   string
	ResourceID     *string
	Changes        map[string]any
}

// Record inserts e through q, which must belong to the transaction of the
// change being described. It sets the ID and the time.
func Record(ctx context.Context, q *dbq.Queries, now time.Time, e Event) error {
	p := dbq.InsertAuditEventParams{
		ID:           ids.New(),
		OccurredAt:   now.UTC().Format(database.TimeLayout),
		ActorKind:    e.ActorKind,
		Source:       e.Source,
		Action:       e.Action,
		ResourceType: e.ResourceType,
	}
	p.OrganizationID = nullable(e.OrganizationID)
	p.ActorUserID = nullable(e.ActorUserID)
	p.ResourceID = nullable(e.ResourceID)
	if e.Changes != nil {
		raw, err := json.Marshal(e.Changes)
		if err != nil {
			return fmt.Errorf("audit: encode changes: %w", err)
		}
		p.Changes = sql.NullString{String: string(raw), Valid: true}
	}
	if err := q.InsertAuditEvent(ctx, p); err != nil {
		return fmt.Errorf("audit: record %s: %w", e.Action, err)
	}
	return nil
}

func nullable(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}
