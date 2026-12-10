package entries

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/timing"
)

// maxPeriodDays is the longest period of a summary or a search: a leap year,
// both ends included.
const maxPeriodDays = 366

// CheckPeriod validates an inclusive period of work dates. Both are required.
func CheckPeriod(from, to string) error {
	start, err := periodDate("date_from", from)
	if err != nil {
		return err
	}
	end, err := periodDate("date_to", to)
	if err != nil {
		return err
	}
	switch {
	case end.Before(start):
		return fieldErr("date_to", "before_start")
	case end.Sub(start) >= maxPeriodDays*24*time.Hour:
		return fieldErr("date_to", "range")
	}
	return nil
}

// periodDate returns the date as midnight UTC, where every day is 24 hours.
func periodDate(field, s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, fieldErr(field, "required")
	}
	d, ok := timing.ParseDate(s)
	if !ok {
		return time.Time{}, fieldErr(field, "invalid")
	}
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC), nil
}

// SummaryParams are the period and optional member of a summary.
type SummaryParams struct{ DateFrom, DateTo, UserID string }

// TimeSums splits registered time. Processed and unprocessed cover billable
// time only.
type TimeSums struct {
	TotalMinutes       int64 `json:"total_minutes"`
	BillableMinutes    int64 `json:"billable_minutes"`
	NonBillableMinutes int64 `json:"non_billable_minutes"`
	ProcessedMinutes   int64 `json:"processed_minutes"`
	UnprocessedMinutes int64 `json:"unprocessed_minutes"`
}

// MileageSums splits registered distance like TimeSums.
type MileageSums struct {
	TotalMeters       int64 `json:"total_meters"`
	BillableMeters    int64 `json:"billable_meters"`
	NonBillableMeters int64 `json:"non_billable_meters"`
	ProcessedMeters   int64 `json:"processed_meters"`
	UnprocessedMeters int64 `json:"unprocessed_meters"`
}

func (t *TimeSums) add(r dbq.ListEntriesRow) {
	n := r.DurationMinutes
	t.TotalMinutes += n
	switch {
	case r.IsBillable != 1:
		t.NonBillableMinutes += n
		return
	case r.ProcessedAt.Valid:
		t.ProcessedMinutes += n
	default:
		t.UnprocessedMinutes += n
	}
	t.BillableMinutes += n
}

func (m *MileageSums) add(r dbq.ListEntriesRow) {
	n := r.DistanceMeters
	m.TotalMeters += n
	switch {
	case r.IsBillable != 1:
		m.NonBillableMeters += n
		return
	case r.ProcessedAt.Valid:
		m.ProcessedMeters += n
	default:
		m.UnprocessedMeters += n
	}
	m.BillableMeters += n
}

// SummaryProject are one project's amounts in a summary.
type SummaryProject struct {
	Project         Ref   `json:"project"`
	Customer        *Ref  `json:"customer"`
	TimeMinutes     int64 `json:"time_minutes"`
	BillableMinutes int64 `json:"billable_minutes"`
	MileageMeters   int64 `json:"mileage_meters"`
	BillableMeters  int64 `json:"billable_meters"`
}

// Summary are the totals of a period. UserID is nil when it covers every
// member.
type Summary struct {
	DateFrom  string           `json:"date_from"`
	DateTo    string           `json:"date_to"`
	UserID    *string          `json:"user_id"`
	Time      TimeSums         `json:"time"`
	Mileage   MileageSums      `json:"mileage"`
	ByProject []SummaryProject `json:"by_project"`
}

// OutstandingProject is one project's billable work that is not processed.
type OutstandingProject struct {
	Project        Ref    `json:"project"`
	Customer       *Ref   `json:"customer"`
	TimeMinutes    int64  `json:"time_minutes"`
	MileageMeters  int64  `json:"mileage_meters"`
	OldestWorkDate string `json:"oldest_work_date"`
}

// Outstanding is the billable work of all dates that is not processed.
type Outstanding struct {
	UserID         *string              `json:"user_id"`
	TimeMinutes    int64                `json:"time_minutes"`
	MileageMeters  int64                `json:"mileage_meters"`
	OldestWorkDate *string              `json:"oldest_work_date"`
	ByProject      []OutstandingProject `json:"by_project"`
}

// memberRef is the user_id of a result: nil when it covers every member.
func memberRef(userID string) *string {
	if userID == "" {
		return nil
	}
	return &userID
}

// byProject groups rows per project, ordered by customer name (internal
// projects last), project name and ID. add receives each row with its
// project's item, which newItem creates for the first one.
func byProject[T any](rows []dbq.ListEntriesRow, newItem func(project Ref, customer *Ref) T, refs func(T) (Ref, *Ref), add func(*T, dbq.ListEntriesRow)) []T {
	out := []T{}
	index := map[string]int{}
	for _, r := range rows {
		i, ok := index[r.ProjectID]
		if !ok {
			i = len(out)
			index[r.ProjectID] = i
			out = append(out, newItem(Ref{ID: r.ProjectID, Name: r.ProjectName, Archived: r.ProjectArchivedAt.Valid},
				customerRef(r.CustomerID, r.CustomerName, r.CustomerArchivedAt)))
		}
		add(&out[i], r)
	}
	slices.SortFunc(out, func(a, b T) int {
		pa, ca := refs(a)
		pb, cb := refs(b)
		return cmp.Or(compareCustomers(ca, cb), compareNames(pa.Name, pb.Name), cmp.Compare(pa.ID, pb.ID))
	})
	return out
}

// Summary totals the entries the list shows for the same period and member.
func (s *Service) Summary(ctx context.Context, orgID string, acc Access, p SummaryParams) (Summary, error) {
	userID, err := acc.user(p.UserID)
	if err != nil {
		return Summary{}, err
	}
	if err := CheckPeriod(p.DateFrom, p.DateTo); err != nil {
		return Summary{}, err
	}
	rows, err := s.rows(ctx, orgID, Filter{DateFrom: p.DateFrom, DateTo: p.DateTo, UserID: userID}, false, -1, 0)
	if err != nil {
		return Summary{}, err
	}
	out := Summary{DateFrom: p.DateFrom, DateTo: p.DateTo, UserID: memberRef(userID)}
	out.ByProject = byProject(rows,
		func(project Ref, customer *Ref) SummaryProject {
			return SummaryProject{Project: project, Customer: customer}
		},
		func(p SummaryProject) (Ref, *Ref) { return p.Project, p.Customer },
		func(item *SummaryProject, r dbq.ListEntriesRow) {
			billable := r.IsBillable == 1
			if r.Kind == KindTime {
				out.Time.add(r)
				item.TimeMinutes += r.DurationMinutes
				if billable {
					item.BillableMinutes += r.DurationMinutes
				}
				return
			}
			out.Mileage.add(r)
			item.MileageMeters += r.DistanceMeters
			if billable {
				item.BillableMeters += r.DistanceMeters
			}
		})
	return out, nil
}

// Outstanding totals the entries the list shows as unprocessed.
func (s *Service) Outstanding(ctx context.Context, orgID string, acc Access, userID string) (Outstanding, error) {
	userID, err := acc.user(userID)
	if err != nil {
		return Outstanding{}, err
	}
	rows, err := s.rows(ctx, orgID, Filter{UserID: userID, State: StateUnprocessed}, false, -1, 0)
	if err != nil {
		return Outstanding{}, err
	}
	out := Outstanding{UserID: memberRef(userID)}
	out.ByProject = byProject(rows,
		func(project Ref, customer *Ref) OutstandingProject {
			return OutstandingProject{Project: project, Customer: customer}
		},
		func(p OutstandingProject) (Ref, *Ref) { return p.Project, p.Customer },
		func(item *OutstandingProject, r dbq.ListEntriesRow) {
			if r.Kind == KindTime {
				out.TimeMinutes += r.DurationMinutes
				item.TimeMinutes += r.DurationMinutes
			} else {
				out.MileageMeters += r.DistanceMeters
				item.MileageMeters += r.DistanceMeters
			}
			if item.OldestWorkDate == "" || r.WorkDate < item.OldestWorkDate {
				item.OldestWorkDate = r.WorkDate
			}
			if out.OldestWorkDate == nil || r.WorkDate < *out.OldestWorkDate {
				date := r.WorkDate
				out.OldestWorkDate = &date
			}
		})
	return out, nil
}
