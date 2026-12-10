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

	CustomerCreated          = "customer.created"
	CustomerUpdated          = "customer.updated"
	CustomerArchived         = "customer.archived"
	CustomerRestored         = "customer.restored"
	ProjectCreated           = "project.created"
	ProjectUpdated           = "project.updated"
	ProjectArchived          = "project.archived"
	ProjectRestored          = "project.restored"
	ProjectWorkTypeRuleSet   = "project.work_type_rule_set"
	ProjectWorkTypeRuleClear = "project.work_type_rule_cleared"
	WorkTypeCreated          = "work_type.created"
	WorkTypeUpdated          = "work_type.updated"
	WorkTypeArchived         = "work_type.archived"
	WorkTypeRestored         = "work_type.restored"
	RouteCreated             = "route.created"
	RouteUpdated             = "route.updated"
	RouteArchived            = "route.archived"
	RouteRestored            = "route.restored"
	OrganizationUpdated      = "organization.updated"

	TimeEntryProcessed    = "time_entry.processed"
	TimeEntryReopened     = "time_entry.reopened"
	MileageEntryProcessed = "mileage_entry.processed"
	MileageEntryReopened  = "mileage_entry.reopened"

	TimeEntryCreated     = "time_entry.created"
	TimeEntryUpdated     = "time_entry.updated"
	TimeEntryDeleted     = "time_entry.deleted"
	TimeEntryRestored    = "time_entry.restored"
	MileageEntryCreated  = "mileage_entry.created"
	MileageEntryUpdated  = "mileage_entry.updated"
	MileageEntryDeleted  = "mileage_entry.deleted"
	MileageEntryRestored = "mileage_entry.restored"

	APITokenCreated = "api_token.created"
	APITokenRevoked = "api_token.revoked"

	AnnualHoursTargetSet     = "annual_hours_target.set"
	AnnualHoursTargetRemoved = "annual_hours_target.removed"

	InstanceBackupCreated = "instance.backup_created"
	InstanceRestored      = "instance.restored"
	OrganizationDeleted   = "organization.deleted"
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
	TokenID        *string // the API token that made the request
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
	p.TokenID = nullable(e.TokenID)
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
