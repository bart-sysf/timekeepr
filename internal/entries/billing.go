package entries

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// MaxBatch is the most entries of a selection, a process or a reopen.
const MaxBatch = 1000

// Reasons an item of a selection cannot be processed or reopened.
const (
	reasonNotFound         = "not_found"
	reasonDeleted          = "deleted"
	reasonVersionConflict  = "version_conflict"
	reasonNotBillable      = "not_billable"
	reasonAlreadyProcessed = "already_processed"
	reasonNotProcessed     = "not_processed"
)

// BillingTotals cover every entry that matches the filter.
type BillingTotals struct {
	Count         int64 `json:"count"`
	TimeCount     int64 `json:"time_count"`
	TimeMinutes   int64 `json:"time_minutes"`
	MileageCount  int64 `json:"mileage_count"`
	MileageMeters int64 `json:"mileage_meters"`
}

// BillingGroup are the matching entries of one project.
type BillingGroup struct {
	Customer      *Ref  `json:"customer"`
	Project       Ref   `json:"project"`
	TimeCount     int64 `json:"time_count"`
	TimeMinutes   int64 `json:"time_minutes"`
	MileageCount  int64 `json:"mileage_count"`
	MileageMeters int64 `json:"mileage_meters"`
}

// Billing is the work that matches a filter, per customer and project.
type Billing struct {
	State           string         `json:"state"`
	MileageExcluded bool           `json:"mileage_excluded"`
	Totals          BillingTotals  `json:"totals"`
	Groups          []BillingGroup `json:"groups"`
}

// SelectionItem names one version of an entry.
type SelectionItem struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// Selection are all entries that match a filter, oldest first. Items is empty
// when there are more than Limit.
type Selection struct {
	Count    int64           `json:"count"`
	Limit    int             `json:"limit"`
	TooLarge bool            `json:"too_large"`
	Items    []SelectionItem `json:"items"`
}

// Problem says why an item of a selection cannot be changed.
type Problem struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// StaleError means that nothing was changed: some entries of the selection
// changed or cannot be processed or reopened.
type StaleError struct{ Problems []Problem }

func (*StaleError) Error() string { return "entries: stale selection" }

// ProcessResult is a processed or reopened selection with its new versions.
// ProcessedAt is nil after a reopen.
type ProcessResult struct {
	Count         int64           `json:"count"`
	TimeMinutes   int64           `json:"time_minutes"`
	MileageMeters int64           `json:"mileage_meters"`
	ProcessedAt   *string         `json:"processed_at,omitempty"`
	Items         []SelectionItem `json:"items"`
}

// Billing totals the entries the list shows for the same filter.
func (s *Service) Billing(ctx context.Context, orgID string, acc Access, f Filter) (Billing, error) {
	var err error
	if f.UserID, err = acc.user(f.UserID); err != nil {
		return Billing{}, err
	}
	rows, err := s.rows(ctx, orgID, f, true, -1, 0)
	if err != nil {
		return Billing{}, err
	}
	out := Billing{State: f.State, MileageExcluded: f.WorkTypeID != ""}
	out.Groups = byProject(rows,
		func(project Ref, customer *Ref) BillingGroup {
			return BillingGroup{Project: project, Customer: customer}
		},
		func(g BillingGroup) (Ref, *Ref) { return g.Project, g.Customer },
		func(g *BillingGroup, r dbq.ListEntriesRow) {
			out.Totals.Count++
			if r.Kind == KindTime {
				out.Totals.TimeCount++
				out.Totals.TimeMinutes += r.DurationMinutes
				g.TimeCount++
				g.TimeMinutes += r.DurationMinutes
				return
			}
			out.Totals.MileageCount++
			out.Totals.MileageMeters += r.DistanceMeters
			g.MileageCount++
			g.MileageMeters += r.DistanceMeters
		})
	// Customers with the same name stay together.
	slices.SortStableFunc(out.Groups, func(a, b BillingGroup) int {
		return cmp.Or(compareCustomers(a.Customer, b.Customer), cmp.Compare(refID(a.Customer), refID(b.Customer)))
	})
	return out, nil
}

func refID(r *Ref) string {
	if r == nil {
		return ""
	}
	return r.ID
}

// Selection names every entry that matches the filter, for Process or Reopen.
func (s *Service) Selection(ctx context.Context, orgID string, f Filter) (Selection, error) {
	rows, err := s.rows(ctx, orgID, f, true, -1, 0)
	if err != nil {
		return Selection{}, err
	}
	out := Selection{Count: int64(len(rows)), Limit: MaxBatch, TooLarge: len(rows) > MaxBatch, Items: []SelectionItem{}}
	if out.TooLarge {
		return out, nil
	}
	for _, r := range rows {
		out.Items = append(out.Items, SelectionItem{Kind: r.Kind, ID: r.ID, Version: r.Version})
	}
	return out, nil
}

// Process marks every item processed, or none of them. With idem, a repeated
// request returns the stored response and the result is zero.
func (s *Service) Process(ctx context.Context, orgID string, a catalog.Actor, items []SelectionItem, idem *Idempotency) (ProcessResult, *Stored, error) {
	return s.setProcessed(ctx, orgID, a, items, idem, true)
}

// Reopen makes every processed item editable again, or none of them.
func (s *Service) Reopen(ctx context.Context, orgID string, a catalog.Actor, items []SelectionItem, idem *Idempotency) (ProcessResult, *Stored, error) {
	return s.setProcessed(ctx, orgID, a, items, idem, false)
}

func checkBatch(items []SelectionItem) error {
	switch {
	case len(items) == 0:
		return fieldErr("items", "required")
	case len(items) > MaxBatch:
		return fieldErr("items", "too_many")
	}
	seen := make(map[[2]string]bool, len(items))
	for _, item := range items {
		key := [2]string{item.Kind, item.ID}
		if seen[key] {
			return fieldErr("items", "duplicate")
		}
		seen[key] = true
	}
	return nil
}

// billed are the values of an entry that processing reads.
type billed struct {
	version, billable        int64
	deletedAt                sql.NullString
	processedAt, processedBy sql.NullString
	minutes, meters          int64
}

func load(ctx context.Context, q *dbq.Queries, orgID string, item SelectionItem) (billed, error) {
	switch item.Kind {
	case KindTime:
		r, err := getTime(ctx, q, orgID, item.ID)
		return billed{version: r.Version, billable: r.IsBillable, deletedAt: r.DeletedAt, processedAt: r.ProcessedAt,
			processedBy: r.ProcessedBy, minutes: r.DurationMinutes}, err
	case KindMileage:
		r, err := getMileage(ctx, q, orgID, item.ID)
		return billed{version: r.Version, billable: r.IsBillable, deletedAt: r.DeletedAt, processedAt: r.ProcessedAt,
			processedBy: r.ProcessedBy, meters: r.DistanceMeters}, err
	}
	return billed{}, ErrNotFound
}

// reason is the first rule that keeps an entry from changing, or "".
func (e billed) reason(version int64, process bool) string {
	switch {
	case e.deletedAt.Valid:
		return reasonDeleted
	case e.version != version:
		return reasonVersionConflict
	case process && e.billable == 0:
		return reasonNotBillable
	case process && e.processedAt.Valid:
		return reasonAlreadyProcessed
	case !process && !e.processedAt.Valid:
		return reasonNotProcessed
	}
	return ""
}

func (s *Service) setProcessed(ctx context.Context, orgID string, a catalog.Actor, items []SelectionItem, idem *Idempotency, process bool) (ProcessResult, *Stored, error) {
	if a.TokenID != "" {
		return ProcessResult{}, nil, ErrForbidden
	}
	if err := checkBatch(items); err != nil {
		return ProcessResult{}, nil, err
	}
	now := s.now()
	return create(ctx, s, idem, now, func(q *dbq.Queries) (ProcessResult, error) {
		found := make([]billed, len(items))
		var problems []Problem
		for i, item := range items {
			e, err := load(ctx, q, orgID, item)
			reason := ""
			switch {
			case errors.Is(err, ErrNotFound):
				reason = reasonNotFound
			case err != nil:
				return ProcessResult{}, err
			default:
				reason = e.reason(item.Version, process)
			}
			if reason != "" {
				problems = append(problems, Problem{Kind: item.Kind, ID: item.ID, Reason: reason})
			}
			found[i] = e
		}
		if problems != nil {
			return ProcessResult{}, &StaleError{Problems: problems}
		}
		out := ProcessResult{Count: int64(len(items)), Items: make([]SelectionItem, len(items))}
		if process {
			at := stamp(now)
			out.ProcessedAt = &at
		}
		for i, item := range items {
			if err := change(ctx, q, now, orgID, a, item, found[i], process); err != nil {
				return ProcessResult{}, err
			}
			out.TimeMinutes += found[i].minutes
			out.MileageMeters += found[i].meters
			out.Items[i] = SelectionItem{Kind: item.Kind, ID: item.ID, Version: item.Version + 1}
		}
		return out, nil
	})
}

// change processes or reopens one checked entry and audits it.
func change(ctx context.Context, q *dbq.Queries, now time.Time, orgID string, a catalog.Actor, item SelectionItem, e billed, process bool) error {
	var at, by sql.NullString
	changes := map[string]any{"processed_at": e.processedAt.String, "processed_by": e.processedBy.String}
	if process {
		at, by = nullStr(stamp(now)), nullStr(a.UserID)
		changes = map[string]any{"processed_at": at.String}
	}
	var err error
	var action, resource string
	if item.Kind == KindTime {
		action, resource = audit.TimeEntryReopened, resourceTime
		if process {
			action = audit.TimeEntryProcessed
		}
		err = q.SetTimeEntryProcessed(ctx, dbq.SetTimeEntryProcessedParams{ProcessedAt: at, ProcessedBy: by,
			At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: item.ID})
	} else {
		action, resource = audit.MileageEntryReopened, resourceMileage
		if process {
			action = audit.MileageEntryProcessed
		}
		err = q.SetMileageEntryProcessed(ctx, dbq.SetMileageEntryProcessedParams{ProcessedAt: at, ProcessedBy: by,
			At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: item.ID})
	}
	if err != nil {
		return err
	}
	return record(ctx, q, now, orgID, a, action, resource, item.ID, changes)
}
