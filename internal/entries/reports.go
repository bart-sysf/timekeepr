package entries

import (
	"cmp"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// The groupings of a breakdown.
const (
	GroupMonth    = "month"
	GroupCustomer = "customer"
	GroupProject  = "project"
	GroupWorkType = "work_type"
	GroupUser     = "user"
)

// noCustomer is the key of the group of internal projects.
const noCustomer = "none"

// BreakdownParams are the period, filters and grouping of a breakdown. The
// filter's Query is never set.
type BreakdownParams struct {
	Filter
	GroupBy string
}

// BreakdownTotals are the sums of a whole breakdown. UtilizationBP is the
// billable share of the time in basis points, nil without time.
type BreakdownTotals struct {
	Time          TimeSums    `json:"time"`
	Mileage       MileageSums `json:"mileage"`
	UtilizationBP *int64      `json:"utilization_bp"`
}

// BreakdownGroup is one group of a breakdown. Customer is set for projects
// with a customer, when grouped by project.
type BreakdownGroup struct {
	Key           string      `json:"key"`
	Name          string      `json:"name"`
	Archived      bool        `json:"archived"`
	Customer      *Ref        `json:"customer"`
	Time          TimeSums    `json:"time"`
	Mileage       MileageSums `json:"mileage"`
	UtilizationBP *int64      `json:"utilization_bp"`
}

// Breakdown is a grouped report. UserID is nil when it covers every member.
type Breakdown struct {
	DateFrom        string           `json:"date_from"`
	DateTo          string           `json:"date_to"`
	UserID          *string          `json:"user_id"`
	GroupBy         string           `json:"group_by"`
	MileageExcluded bool             `json:"mileage_excluded"`
	Totals          BreakdownTotals  `json:"totals"`
	Groups          []BreakdownGroup `json:"groups"`
}

// TripMonth totals the trips of one calendar month.
type TripMonth struct {
	Month       string `json:"month"`
	TripCount   int64  `json:"trip_count"`
	TotalMeters int64  `json:"total_meters"`
}

// Trip is one business trip of the log.
type Trip struct {
	ID             string  `json:"id"`
	WorkDate       string  `json:"work_date"`
	User           UserRef `json:"user"`
	Origin         string  `json:"origin"`
	Destination    string  `json:"destination"`
	ReturnTrip     bool    `json:"return_trip"`
	Purpose        string  `json:"purpose"`
	DistanceMeters int64   `json:"distance_meters"`
	Project        Ref     `json:"project"`
	Customer       *Ref    `json:"customer"`
	Billable       bool    `json:"billable"`
	State          string  `json:"state"`
}

// TripLog lists the business trips of a period. UserID is nil when it covers
// every member.
type TripLog struct {
	DateFrom    string      `json:"date_from"`
	DateTo      string      `json:"date_to"`
	UserID      *string     `json:"user_id"`
	TripCount   int64       `json:"trip_count"`
	TotalMeters int64       `json:"total_meters"`
	Months      []TripMonth `json:"months"`
	Trips       []Trip      `json:"trips"`
}

// basisPoints is part of whole in basis points, rounded half up.
func basisPoints(part, whole int64) int64 { return (part*10000 + whole/2) / whole }

func utilizationBP(billable, total int64) *int64 {
	if total == 0 {
		return nil
	}
	bp := basisPoints(billable, total)
	return &bp
}

// months lists the calendar months (YYYY-MM) of a checked period.
func months(from, to string) []string {
	var out []string
	month, _ := time.Parse("2006-01", from[:7])
	for s := month.Format("2006-01"); s <= to[:7]; s = month.Format("2006-01") {
		out = append(out, s)
		month = month.AddDate(0, 1, 0)
	}
	return out
}

// groupOf returns the group a row belongs to, without sums.
func groupOf(groupBy string, r dbq.ListEntriesRow, removed map[string]bool) BreakdownGroup {
	switch groupBy {
	case GroupCustomer:
		if !r.CustomerID.Valid {
			return BreakdownGroup{Key: noCustomer}
		}
		return BreakdownGroup{Key: r.CustomerID.String, Name: r.CustomerName.String, Archived: r.CustomerArchivedAt.Valid}
	case GroupProject:
		return BreakdownGroup{Key: r.ProjectID, Name: r.ProjectName, Archived: r.ProjectArchivedAt.Valid,
			Customer: customerRef(r.CustomerID, r.CustomerName, r.CustomerArchivedAt)}
	case GroupWorkType:
		return BreakdownGroup{Key: r.WorkTypeID, Name: r.WorkTypeName, Archived: r.WorkTypeArchivedAt.Valid}
	case GroupUser:
		return BreakdownGroup{Key: r.UserID, Name: r.UserName, Archived: removed[r.UserID]}
	}
	month := r.WorkDate[:7]
	return BreakdownGroup{Key: month, Name: month}
}

func compareGroups(groupBy string) func(a, b BreakdownGroup) int {
	return func(a, b BreakdownGroup) int {
		switch groupBy {
		case GroupMonth:
			return cmp.Compare(a.Key, b.Key)
		case GroupCustomer:
			return cmp.Or(cmp.Compare(boolInt(a.Key == noCustomer), boolInt(b.Key == noCustomer)),
				compareNames(a.Name, b.Name), cmp.Compare(a.Key, b.Key))
		case GroupProject:
			return cmp.Or(compareCustomers(a.Customer, b.Customer), compareNames(a.Name, b.Name), cmp.Compare(a.Key, b.Key))
		}
		return cmp.Or(compareNames(a.Name, b.Name), cmp.Compare(a.Key, b.Key))
	}
}

// removedMembers are the users whose membership is removed.
func (s *Service) removedMembers(ctx context.Context, orgID string) (map[string]bool, error) {
	states, err := s.DB.Queries().ListMembershipStates(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("entries: memberships: %w", err)
	}
	out := map[string]bool{}
	for _, m := range states {
		out[m.UserID] = m.RemovedAt.Valid
	}
	return out, nil
}

// Breakdown groups the entries the list shows for the same filter.
func (s *Service) Breakdown(ctx context.Context, orgID string, acc Access, p BreakdownParams) (Breakdown, error) {
	f := p.Filter
	var err error
	if f.UserID, err = acc.user(f.UserID); err != nil {
		return Breakdown{}, err
	}
	if !slices.Contains([]string{GroupMonth, GroupCustomer, GroupProject, GroupWorkType, GroupUser}, p.GroupBy) {
		return Breakdown{}, fieldErr("group_by", "invalid")
	}
	if err := CheckPeriod(f.DateFrom, f.DateTo); err != nil {
		return Breakdown{}, err
	}
	out := Breakdown{DateFrom: f.DateFrom, DateTo: f.DateTo, UserID: memberRef(f.UserID), GroupBy: p.GroupBy,
		MileageExcluded: p.GroupBy == GroupWorkType || f.WorkTypeID != "", Groups: []BreakdownGroup{}}
	if out.MileageExcluded {
		if f.Kind == KindMileage {
			return Breakdown{}, fieldErr("kind", "invalid")
		}
		f.Kind = KindTime
	}
	rows, err := s.rows(ctx, orgID, f, true, -1, 0)
	if err != nil {
		return Breakdown{}, err
	}
	var removed map[string]bool
	if p.GroupBy == GroupUser {
		if removed, err = s.removedMembers(ctx, orgID); err != nil {
			return Breakdown{}, err
		}
	}
	index := map[string]int{}
	add := func(g BreakdownGroup) int {
		i, ok := index[g.Key]
		if !ok {
			i = len(out.Groups)
			index[g.Key] = i
			out.Groups = append(out.Groups, g)
		}
		return i
	}
	// Every month of the period is a group, with or without entries.
	if p.GroupBy == GroupMonth {
		for _, m := range months(f.DateFrom, f.DateTo) {
			add(BreakdownGroup{Key: m, Name: m})
		}
	}
	for _, r := range rows {
		i := add(groupOf(p.GroupBy, r, removed))
		g := &out.Groups[i]
		if r.Kind == KindTime {
			g.Time.add(r)
			out.Totals.Time.add(r)
		} else {
			g.Mileage.add(r)
			out.Totals.Mileage.add(r)
		}
	}
	slices.SortFunc(out.Groups, compareGroups(p.GroupBy))
	for i := range out.Groups {
		g := &out.Groups[i]
		g.UtilizationBP = utilizationBP(g.Time.BillableMinutes, g.Time.TotalMinutes)
	}
	out.Totals.UtilizationBP = utilizationBP(out.Totals.Time.BillableMinutes, out.Totals.Time.TotalMinutes)
	return out, nil
}

// TripLog lists every trip of the period, oldest first, with monthly totals.
func (s *Service) TripLog(ctx context.Context, orgID string, acc Access, p SummaryParams) (TripLog, error) {
	userID, err := acc.user(p.UserID)
	if err != nil {
		return TripLog{}, err
	}
	if err := CheckPeriod(p.DateFrom, p.DateTo); err != nil {
		return TripLog{}, err
	}
	rows, err := s.rows(ctx, orgID, Filter{Kind: KindMileage, DateFrom: p.DateFrom, DateTo: p.DateTo, UserID: userID}, true, MaxExportRows+1, 0)
	if err != nil {
		return TripLog{}, err
	}
	if len(rows) > MaxExportRows {
		return TripLog{}, ErrExportTooLarge
	}
	out := TripLog{DateFrom: p.DateFrom, DateTo: p.DateTo, UserID: memberRef(userID), Trips: make([]Trip, 0, len(rows))}
	index := map[string]int{}
	for _, m := range months(p.DateFrom, p.DateTo) {
		index[m] = len(out.Months)
		out.Months = append(out.Months, TripMonth{Month: m})
	}
	for _, r := range rows {
		out.Trips = append(out.Trips, Trip{ID: r.ID, WorkDate: r.WorkDate, User: UserRef{ID: r.UserID, DisplayName: r.UserName},
			Origin: r.Origin, Destination: r.Destination, ReturnTrip: r.ReturnTrip == 1, Purpose: r.Purpose, DistanceMeters: r.DistanceMeters,
			Project:  Ref{ID: r.ProjectID, Name: r.ProjectName, Archived: r.ProjectArchivedAt.Valid},
			Customer: customerRef(r.CustomerID, r.CustomerName, r.CustomerArchivedAt),
			Billable: r.IsBillable == 1, State: state(r.IsBillable, r.ProcessedAt)})
		m := &out.Months[index[r.WorkDate[:7]]]
		m.TripCount++
		m.TotalMeters += r.DistanceMeters
		out.TripCount++
		out.TotalMeters += r.DistanceMeters
	}
	return out, nil
}

var breakdownHeader = []string{"row_type", "group_by", "key", "name", "archived", "customer", "time_minutes", "billable_minutes",
	"non_billable_minutes", "processed_minutes", "unprocessed_minutes", "distance_meters", "distance_km", "billable_meters",
	"non_billable_meters", "processed_meters", "unprocessed_meters", "utilization_percent"}

var tripLogHeader = []string{"row_type", "month", "work_date", "user", "origin", "destination", "return_trip", "purpose",
	"distance_meters", "distance_km", "project", "customer", "billable", "state", "entry_id"}

// utilizationPercent formats basis points as a percentage with two decimals.
func utilizationPercent(bp *int64) string {
	if bp == nil {
		return ""
	}
	return fmt.Sprintf("%d.%02d", *bp/100, *bp%100)
}

// writeRecords writes a CSV file in the format of WriteCSV.
func writeRecords(w io.Writer, header []string, records [][]string) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	out.UseCRLF = true
	if err := out.Write(header); err != nil {
		return err
	}
	return out.WriteAll(records)
}

// WriteBreakdownCSV writes one row per group and a total row.
func (s *Service) WriteBreakdownCSV(_ context.Context, w io.Writer, b Breakdown) error {
	number := func(n int64) string { return strconv.FormatInt(n, 10) }
	sums := func(row []string, t TimeSums, m MileageSums, bp *int64) []string {
		return append(row, number(t.TotalMinutes), number(t.BillableMinutes), number(t.NonBillableMinutes), number(t.ProcessedMinutes),
			number(t.UnprocessedMinutes), number(m.TotalMeters), distanceKM(m.TotalMeters), number(m.BillableMeters),
			number(m.NonBillableMeters), number(m.ProcessedMeters), number(m.UnprocessedMeters), utilizationPercent(bp))
	}
	records := make([][]string, 0, len(b.Groups)+1)
	for _, g := range b.Groups {
		customer := ""
		if g.Customer != nil {
			customer = g.Customer.Name
		}
		records = append(records, sums([]string{"group", b.GroupBy, g.Key, safeCell(g.Name), strconv.FormatBool(g.Archived), safeCell(customer)},
			g.Time, g.Mileage, g.UtilizationBP))
	}
	records = append(records, sums([]string{"total", b.GroupBy, "", "", "", ""}, b.Totals.Time, b.Totals.Mileage, b.Totals.UtilizationBP))
	return writeRecords(w, breakdownHeader, records)
}

// WriteTripLogCSV writes each month's trips and total, then the period total.
func (s *Service) WriteTripLogCSV(_ context.Context, w io.Writer, t TripLog) error {
	total := func(rowType, month string, meters int64) []string {
		return []string{rowType, month, "", "", "", "", "", "", strconv.FormatInt(meters, 10), distanceKM(meters), "", "", "", "", ""}
	}
	records := make([][]string, 0, len(t.Trips)+len(t.Months)+1)
	next := 0 // trips are in date order, so each month's follow one another
	for _, m := range t.Months {
		for ; next < len(t.Trips) && t.Trips[next].WorkDate[:7] == m.Month; next++ {
			trip := t.Trips[next]
			customer := ""
			if trip.Customer != nil {
				customer = trip.Customer.Name
			}
			records = append(records, []string{"trip", m.Month, trip.WorkDate, safeCell(trip.User.DisplayName), safeCell(trip.Origin),
				safeCell(trip.Destination), strconv.FormatBool(trip.ReturnTrip), safeCell(trip.Purpose),
				strconv.FormatInt(trip.DistanceMeters, 10), distanceKM(trip.DistanceMeters), safeCell(trip.Project.Name), safeCell(customer),
				strconv.FormatBool(trip.Billable), trip.State, trip.ID})
		}
		records = append(records, total("month_total", m.Month, m.TotalMeters))
	}
	records = append(records, total("period_total", "", t.TotalMeters))
	return writeRecords(w, tripLogHeader, records)
}
