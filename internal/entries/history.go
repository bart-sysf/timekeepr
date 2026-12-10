package entries

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// Actor is who made a change: a user, or the operator through the CLI.
type Actor struct {
	Kind        string `json:"kind"`
	ID          string `json:"id,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
}

// HistoryItem is one change of an entry. Action is the audit action without the
// resource: created, updated, deleted, restored, processed or reopened.
type HistoryItem struct {
	OccurredAt string          `json:"occurred_at"`
	Action     string          `json:"action"`
	Actor      Actor           `json:"actor"`
	Source     string          `json:"source"`
	Changes    json.RawMessage `json:"changes"`
}

// History returns the changes of an entry, oldest first. It works for deleted
// entries.
func (s *Service) History(ctx context.Context, orgID, kind, id string, acc Access) ([]HistoryItem, error) {
	q := s.DB.Queries()
	resource := resourceTime
	var err error
	var owner string
	switch kind {
	case KindTime:
		var row dbq.GetTimeEntryRow
		row, err = getTime(ctx, q, orgID, id)
		owner = row.UserID
	case KindMileage:
		resource = resourceMileage
		var row dbq.GetMileageEntryRow
		row, err = getMileage(ctx, q, orgID, id)
		owner = row.UserID
	default:
		err = ErrNotFound
	}
	if err == nil && !acc.allows(owner) {
		err = ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.ListResourceAuditEvents(ctx, dbq.ListResourceAuditEventsParams{OrganizationID: nullStr(orgID), ResourceType: resource, ResourceID: nullStr(id)})
	if err != nil {
		return nil, fmt.Errorf("entries: history: %w", err)
	}
	items := make([]HistoryItem, 0, len(rows))
	for _, r := range rows {
		item := HistoryItem{OccurredAt: r.OccurredAt, Action: strings.TrimPrefix(r.Action, resource+"."), Source: r.Source,
			Actor: Actor{Kind: r.ActorKind}}
		if r.ActorKind == audit.ActorUser {
			item.Actor.ID, item.Actor.DisplayName = r.ActorUserID.String, r.ActorName.String
		}
		if r.Changes.Valid {
			item.Changes = json.RawMessage(r.Changes.String)
		}
		items = append(items, item)
	}
	return items, nil
}
