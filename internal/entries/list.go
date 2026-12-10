package entries

import (
	"context"
	"fmt"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// Filter narrows the entry list and the export. Empty values don't filter.
// The caller validates the values.
type Filter struct {
	Kind             string // KindTime or KindMileage
	DateFrom, DateTo string // inclusive, YYYY-MM-DD
	UserID           string
	Customer         string // a customer ID, or "none" for internal projects
	ProjectID        string
	WorkTypeID       string // set excludes mileage
	State            string
	Query            string // case-insensitive substring of texts and names
}

// ListParams are a filter with the order and the page.
type ListParams struct {
	Filter
	Ascending     bool
	Limit, Offset int
}

// Totals cover every row that matches the filter.
type Totals struct {
	Count         int64 `json:"count"`
	TimeMinutes   int64 `json:"time_minutes"`
	MileageMeters int64 `json:"mileage_meters"`
}

// Page is one page of the unified list.
type Page struct {
	Items      []Item `json:"items"`
	NextOffset *int   `json:"next_offset"`
	Totals     Totals `json:"totals"`
}

// optional turns an empty filter value into SQL NULL.
func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (f Filter) params(orgID string) dbq.EntryTotalsParams {
	return dbq.EntryTotalsParams{OrganizationID: orgID, Kind: optional(f.Kind), DateFrom: optional(f.DateFrom), DateTo: optional(f.DateTo),
		UserID: optional(f.UserID), Customer: optional(f.Customer), ProjectID: optional(f.ProjectID), WorkTypeID: optional(f.WorkTypeID),
		State: optional(f.State), Search: optional(strings.ToLower(strings.TrimSpace(f.Query)))}
}

func (s *Service) totals(ctx context.Context, orgID string, f Filter) (Totals, error) {
	r, err := s.DB.Queries().EntryTotals(ctx, f.params(orgID))
	if err != nil {
		return Totals{}, fmt.Errorf("entries: totals: %w", err)
	}
	return Totals{Count: r.TotalCount, TimeMinutes: r.TimeMinutes, MileageMeters: r.MileageMeters}, nil
}

// rows returns matching entries ordered by work date, creation time and ID.
func (s *Service) rows(ctx context.Context, orgID string, f Filter, ascending bool, limit, offset int) ([]dbq.ListEntriesRow, error) {
	p := f.params(orgID)
	rows, err := s.DB.Queries().ListEntries(ctx, dbq.ListEntriesParams{Ascending: boolInt(ascending), OrganizationID: p.OrganizationID,
		Kind: p.Kind, DateFrom: p.DateFrom, DateTo: p.DateTo, UserID: p.UserID, Customer: p.Customer, ProjectID: p.ProjectID,
		WorkTypeID: p.WorkTypeID, State: p.State, Search: p.Search, RowLimit: int64(limit), RowOffset: int64(offset)})
	if err != nil {
		return nil, fmt.Errorf("entries: list: %w", err)
	}
	return rows, nil
}

// List returns time and mileage together.
func (s *Service) List(ctx context.Context, orgID string, acc Access, p ListParams) (Page, error) {
	var err error
	if p.UserID, err = acc.user(p.UserID); err != nil {
		return Page{}, err
	}
	rows, err := s.rows(ctx, orgID, p.Filter, p.Ascending, p.Limit+1, p.Offset)
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: make([]Item, 0, len(rows))}
	if len(rows) > p.Limit {
		next := p.Offset + p.Limit
		out.NextOffset, rows = &next, rows[:p.Limit]
	}
	for _, r := range rows {
		if r.Kind == KindTime {
			out.Items = append(out.Items, toTime(r))
		} else {
			out.Items = append(out.Items, toMileage(r))
		}
	}
	out.Totals, err = s.totals(ctx, orgID, p.Filter)
	return out, err
}
