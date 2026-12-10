package entries

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/timing"
)

// The first and last Monday whose whole week lies in the 2000–2099 date range.
const (
	firstWeek = "2000-01-03"
	lastWeek  = "2099-12-21"
)

// maxDescriptions limits the suggestions of one row.
const maxDescriptions = 10

// ErrBadWeek rejects a week start that is not a Monday in range.
var ErrBadWeek = errors.New("entries: start is not a Monday in range")

// WeekUser is the member whose week is shown.
type WeekUser struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Disabled    bool   `json:"disabled"`
}

// WeekTimeRow is one project and work type, with the entries of each day.
type WeekTimeRow struct {
	Project      Ref            `json:"project"`
	Customer     *Ref           `json:"customer"`
	WorkType     Ref            `json:"work_type"`
	Cells        [7][]TimeEntry `json:"cells"`
	TotalMinutes int64          `json:"total_minutes"`
	Descriptions []string       `json:"descriptions"`
}

// WeekMileageRow is one project and journey, with the entries of each day.
type WeekMileageRow struct {
	Project      Ref               `json:"project"`
	Customer     *Ref              `json:"customer"`
	Origin       string            `json:"origin"`
	Destination  string            `json:"destination"`
	ReturnTrip   bool              `json:"return_trip"`
	Cells        [7][]MileageEntry `json:"cells"`
	TotalMeters  int64             `json:"total_meters"`
	Descriptions []string          `json:"descriptions"`
}

// WeekPreviousTimeRow is a time row of last week that can be carried over.
type WeekPreviousTimeRow struct {
	Project      Ref      `json:"project"`
	Customer     *Ref     `json:"customer"`
	WorkType     Ref      `json:"work_type"`
	Descriptions []string `json:"descriptions"`
}

// WeekPreviousMileageRow is a mileage row of last week that can be carried over.
type WeekPreviousMileageRow struct {
	Project      Ref      `json:"project"`
	Customer     *Ref     `json:"customer"`
	Origin       string   `json:"origin"`
	Destination  string   `json:"destination"`
	ReturnTrip   bool     `json:"return_trip"`
	Descriptions []string `json:"descriptions"`
}

// WeekPreviousRows are last week's rows that this week does not have.
type WeekPreviousRows struct {
	Time    []WeekPreviousTimeRow    `json:"time"`
	Mileage []WeekPreviousMileageRow `json:"mileage"`
}

// WeekDayTotal sums one day.
type WeekDayTotal struct {
	Date          string `json:"date"`
	TimeMinutes   int64  `json:"time_minutes"`
	MileageMeters int64  `json:"mileage_meters"`
}

// WeekTotals sums the week and each of its days.
type WeekTotals struct {
	TimeMinutes   int64           `json:"time_minutes"`
	MileageMeters int64           `json:"mileage_meters"`
	Days          [7]WeekDayTotal `json:"days"`
}

// Week is one member's week from Monday to Sunday.
type Week struct {
	Start        string           `json:"start"`
	End          string           `json:"end"`
	Today        string           `json:"today"`
	Days         [7]string        `json:"days"`
	User         WeekUser         `json:"user"`
	TimeRows     []WeekTimeRow    `json:"time_rows"`
	MileageRows  []WeekMileageRow `json:"mileage_rows"`
	Totals       WeekTotals       `json:"totals"`
	PreviousRows WeekPreviousRows `json:"previous_rows"`
}

type timeKey struct{ project, workType string }

type mileageKey struct {
	project, origin, destination string
	returnTrip                   bool
}

func timeKeyOf(r dbq.ListEntriesRow) timeKey { return timeKey{r.ProjectID, r.WorkTypeID} }

func mileageKeyOf(r dbq.ListEntriesRow) mileageKey {
	return mileageKey{r.ProjectID, r.Origin, r.Destination, r.ReturnTrip == 1}
}

// WeekStart returns the Monday of the week containing date (YYYY-MM-DD).
func WeekStart(date string) (string, bool) {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return "", false
	}
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7)).Format(time.DateOnly), true
}

// addDays moves a date that is known to be valid.
func addDays(date string, n int) string {
	t, _ := time.Parse(time.DateOnly, date)
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

func validWeekStart(start string) bool {
	if _, ok := timing.ParseDate(start); !ok {
		return false
	}
	monday, ok := WeekStart(start)
	return ok && monday == start && start >= firstWeek && start <= lastWeek
}

// Week returns userID's week starting at start ("" = this week in org.Timezone).
// Rows and totals cover the entries the entry list shows for those dates.
func (s *Service) Week(ctx context.Context, org Org, acc Access, userID, start string) (Week, error) {
	userID, err := acc.user(userID)
	if err != nil {
		return Week{}, err
	}
	today := s.Today(org.Timezone)
	if start == "" {
		start, _ = WeekStart(today)
	}
	if !validWeekStart(start) {
		return Week{}, ErrBadWeek
	}
	member, err := s.DB.Queries().GetWeekMember(ctx, dbq.GetWeekMemberParams{OrganizationID: org.ID, UserID: userID})
	if err != nil {
		if err = notFound(err); errors.Is(err, ErrNotFound) {
			return Week{}, err
		}
		return Week{}, fmt.Errorf("entries: week member: %w", err)
	}
	cur, err := s.rows(ctx, org.ID, Filter{UserID: userID, DateFrom: start, DateTo: addDays(start, 6)}, true, -1, 0)
	if err != nil {
		return Week{}, err
	}
	prev, err := s.rows(ctx, org.ID, Filter{UserID: userID, DateFrom: addDays(start, -7), DateTo: addDays(start, -1)}, true, -1, 0)
	if err != nil {
		return Week{}, err
	}

	out := Week{Start: start, End: addDays(start, 6), Today: today,
		User:     WeekUser{ID: member.ID, DisplayName: member.DisplayName, Disabled: member.DisabledAt.Valid},
		TimeRows: []WeekTimeRow{}, MileageRows: []WeekMileageRow{},
		PreviousRows: WeekPreviousRows{Time: []WeekPreviousTimeRow{}, Mileage: []WeekPreviousMileageRow{}}}
	day := map[string]int{}
	for i := range out.Days {
		out.Days[i] = addDays(start, i)
		out.Totals.Days[i].Date = out.Days[i]
		day[out.Days[i]] = i
	}
	timeTexts, mileageTexts := descriptions(prev, cur)

	timeRows, mileageRows := map[timeKey]int{}, map[mileageKey]int{}
	for _, r := range cur {
		d := day[r.WorkDate]
		if r.Kind == KindTime {
			e, key := toTime(r), timeKeyOf(r)
			i, ok := timeRows[key]
			if !ok {
				i = len(out.TimeRows)
				timeRows[key] = i
				row := WeekTimeRow{Project: e.Project, Customer: e.Customer, WorkType: e.WorkType, Descriptions: timeTexts[key]}
				for c := range row.Cells {
					row.Cells[c] = []TimeEntry{}
				}
				out.TimeRows = append(out.TimeRows, row)
			}
			out.TimeRows[i].Cells[d] = append(out.TimeRows[i].Cells[d], e)
			out.TimeRows[i].TotalMinutes += e.DurationMinutes
			out.Totals.Days[d].TimeMinutes += e.DurationMinutes
			out.Totals.TimeMinutes += e.DurationMinutes
			continue
		}
		e, key := toMileage(r), mileageKeyOf(r)
		i, ok := mileageRows[key]
		if !ok {
			i = len(out.MileageRows)
			mileageRows[key] = i
			row := WeekMileageRow{Project: e.Project, Customer: e.Customer, Origin: e.Origin, Destination: e.Destination,
				ReturnTrip: e.ReturnTrip, Descriptions: mileageTexts[key]}
			for c := range row.Cells {
				row.Cells[c] = []MileageEntry{}
			}
			out.MileageRows = append(out.MileageRows, row)
		}
		out.MileageRows[i].Cells[d] = append(out.MileageRows[i].Cells[d], e)
		out.MileageRows[i].TotalMeters += e.DistanceMeters
		out.Totals.Days[d].MileageMeters += e.DistanceMeters
		out.Totals.MileageMeters += e.DistanceMeters
	}

	// Last week's rows that are not in this week and can still be registered on.
	for _, r := range prev {
		if r.ProjectArchivedAt.Valid {
			continue
		}
		if r.Kind == KindTime {
			key := timeKeyOf(r)
			if _, seen := timeRows[key]; seen || r.WorkTypeArchivedAt.Valid {
				continue
			}
			timeRows[key] = -1
			e := toTime(r)
			out.PreviousRows.Time = append(out.PreviousRows.Time,
				WeekPreviousTimeRow{Project: e.Project, Customer: e.Customer, WorkType: e.WorkType, Descriptions: timeTexts[key]})
			continue
		}
		key := mileageKeyOf(r)
		if _, seen := mileageRows[key]; seen {
			continue
		}
		mileageRows[key] = -1
		e := toMileage(r)
		out.PreviousRows.Mileage = append(out.PreviousRows.Mileage, WeekPreviousMileageRow{Project: e.Project, Customer: e.Customer,
			Origin: e.Origin, Destination: e.Destination, ReturnTrip: e.ReturnTrip, Descriptions: mileageTexts[key]})
	}

	slices.SortFunc(out.TimeRows, func(a, b WeekTimeRow) int {
		return compareTimeRows(a.Customer, a.Project, a.WorkType, b.Customer, b.Project, b.WorkType)
	})
	slices.SortFunc(out.PreviousRows.Time, func(a, b WeekPreviousTimeRow) int {
		return compareTimeRows(a.Customer, a.Project, a.WorkType, b.Customer, b.Project, b.WorkType)
	})
	slices.SortFunc(out.MileageRows, func(a, b WeekMileageRow) int {
		return compareMileageRows(a.Customer, a.Project, a.Origin, a.Destination, a.ReturnTrip,
			b.Customer, b.Project, b.Origin, b.Destination, b.ReturnTrip)
	})
	slices.SortFunc(out.PreviousRows.Mileage, func(a, b WeekPreviousMileageRow) int {
		return compareMileageRows(a.Customer, a.Project, a.Origin, a.Destination, a.ReturnTrip,
			b.Customer, b.Project, b.Origin, b.Destination, b.ReturnTrip)
	})
	return out, nil
}

// descriptions collects each row's distinct texts, newest first. Both lists are
// in ascending order and prev precedes cur. Every key it returns has a slice.
func descriptions(prev, cur []dbq.ListEntriesRow) (map[timeKey][]string, map[mileageKey][]string) {
	times, trips := map[timeKey][]string{}, map[mileageKey][]string{}
	add := func(texts []string, text string) []string {
		if len(texts) >= maxDescriptions || slices.Contains(texts, text) {
			return texts
		}
		return append(texts, text)
	}
	all := slices.Concat(prev, cur)
	for _, r := range slices.Backward(all) {
		if r.Kind == KindTime {
			key := timeKeyOf(r)
			times[key] = add(times[key], r.Description)
		} else {
			key := mileageKeyOf(r)
			trips[key] = add(trips[key], r.Purpose)
		}
	}
	return times, trips
}

func compareNames(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) }

// compareCustomers orders by name, with internal projects last.
func compareCustomers(a, b *Ref) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return compareNames(a.Name, b.Name)
}

func compareTimeRows(ac *Ref, ap, aw Ref, bc *Ref, bp, bw Ref) int {
	return cmp.Or(compareCustomers(ac, bc), compareNames(ap.Name, bp.Name), compareNames(aw.Name, bw.Name),
		cmp.Compare(ap.ID, bp.ID), cmp.Compare(aw.ID, bw.ID))
}

func compareMileageRows(ac *Ref, ap Ref, ao, ad string, ar bool, bc *Ref, bp Ref, bo, bd string, br bool) int {
	return cmp.Or(compareCustomers(ac, bc), compareNames(ap.Name, bp.Name), cmp.Compare(ao, bo), cmp.Compare(ad, bd),
		cmp.Compare(boolInt(ar), boolInt(br)), cmp.Compare(ap.ID, bp.ID))
}
