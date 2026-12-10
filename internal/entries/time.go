package entries

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/billability"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/timing"
)

const resourceTime = "time_entry"

// Timing is the start and end of a time entry registered by clock times.
type Timing struct {
	StartTime  string `json:"start_time"`
	EndTime    string `json:"end_time"`
	EndNextDay bool   `json:"end_next_day"`
	Timezone   string `json:"timezone"`
}

// TimeEntry is a time entry as the API shows it.
type TimeEntry struct {
	Kind             string  `json:"kind"`
	ID               string  `json:"id"`
	User             UserRef `json:"user"`
	Project          Ref     `json:"project"`
	Customer         *Ref    `json:"customer"`
	WorkType         Ref     `json:"work_type"`
	WorkDate         string  `json:"work_date"`
	DurationMinutes  int64   `json:"duration_minutes"`
	Timing           *Timing `json:"timing"`
	Description      string  `json:"description"`
	BillableOverride *bool   `json:"billable_override"`
	IsBillable       bool    `json:"is_billable"`
	State            string  `json:"state"`
	ProcessedAt      *string `json:"processed_at"`
	Deleted          bool    `json:"deleted"`
	Source           string  `json:"source"`
	Version          int64   `json:"version"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
}

func (TimeEntry) entry() {}

// TimeFields is the body of a time create or PATCH.
type TimeFields struct {
	UserID           catalog.Opt[string] `json:"user_id"`
	ProjectID        catalog.Opt[string] `json:"project_id"`
	WorkTypeID       catalog.Opt[string] `json:"work_type_id"`
	WorkDate         catalog.Opt[string] `json:"work_date"`
	DurationMinutes  catalog.Opt[int64]  `json:"duration_minutes"`
	StartTime        catalog.Opt[string] `json:"start_time"`
	EndTime          catalog.Opt[string] `json:"end_time"`
	EndNextDay       catalog.Opt[bool]   `json:"end_next_day"`
	Timezone         catalog.Opt[string] `json:"timezone"`
	Description      catalog.Opt[string] `json:"description"`
	BillableOverride catalog.Opt[bool]   `json:"billable_override"`
}

// timeState holds the stored values a create or PATCH decides.
type timeState struct {
	userID, projectID, workTypeID, workDate string
	minutes                                 int64
	start, end, zone                        sql.NullString
	nextDay                                 sql.NullInt64
	description                             string
	override                                sql.NullInt64
	billable                                bool
}

func (t timeState) fields() map[string]any {
	return map[string]any{"user_id": t.userID, "project_id": t.projectID, "work_type_id": t.workTypeID, "work_date": t.workDate,
		"duration_minutes": t.minutes, "start_time": auditString(t.start), "end_time": auditString(t.end), "end_next_day": auditBool(t.nextDay),
		"timezone": auditString(t.zone), "description": t.description, "billable_override": auditBool(t.override), "is_billable": t.billable}
}

func timeRow(r dbq.GetTimeEntryRow) dbq.ListEntriesRow {
	return dbq.ListEntriesRow{Kind: KindTime, ID: r.ID, UserID: r.UserID, UserName: r.UserName, ProjectID: r.ProjectID, ProjectName: r.ProjectName,
		ProjectArchivedAt: r.ProjectArchivedAt, CustomerID: r.CustomerID, CustomerName: r.CustomerName, CustomerArchivedAt: r.CustomerArchivedAt,
		WorkTypeID: r.WorkTypeID, WorkTypeName: r.WorkTypeName, WorkTypeArchivedAt: r.WorkTypeArchivedAt, WorkDate: r.WorkDate,
		DurationMinutes: r.DurationMinutes, StartTime: r.StartTime, EndTime: r.EndTime, EndNextDay: r.EndNextDay, Timezone: r.Timezone,
		Description: r.Description, BillableOverride: r.BillableOverride, IsBillable: r.IsBillable, ProcessedAt: r.ProcessedAt,
		DeletedAt: r.DeletedAt, Version: r.Version, CreatedAt: r.CreatedAt, CreatedSource: r.CreatedSource, UpdatedAt: r.UpdatedAt}
}

func toTime(r dbq.ListEntriesRow) TimeEntry {
	out := TimeEntry{Kind: KindTime, ID: r.ID, User: UserRef{ID: r.UserID, DisplayName: r.UserName},
		Project:  Ref{ID: r.ProjectID, Name: r.ProjectName, Archived: r.ProjectArchivedAt.Valid},
		Customer: customerRef(r.CustomerID, r.CustomerName, r.CustomerArchivedAt),
		WorkType: Ref{ID: r.WorkTypeID, Name: r.WorkTypeName, Archived: r.WorkTypeArchivedAt.Valid},
		WorkDate: r.WorkDate, DurationMinutes: r.DurationMinutes, Description: r.Description,
		BillableOverride: boolPtr(r.BillableOverride), IsBillable: r.IsBillable == 1, State: state(r.IsBillable, r.ProcessedAt),
		ProcessedAt: strPtr(r.ProcessedAt), Deleted: r.DeletedAt.Valid, Source: r.CreatedSource, Version: r.Version,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.StartTime.Valid {
		out.Timing = &Timing{StartTime: r.StartTime.String, EndTime: r.EndTime.String, EndNextDay: r.EndNextDay.Int64 == 1, Timezone: r.Timezone.String}
	}
	return out
}

func getTime(ctx context.Context, q *dbq.Queries, orgID, id string) (dbq.GetTimeEntryRow, error) {
	r, err := q.GetTimeEntry(ctx, dbq.GetTimeEntryParams{OrganizationID: orgID, ID: id})
	return r, notFound(err)
}

func readTime(ctx context.Context, q *dbq.Queries, orgID, id string) (TimeEntry, error) {
	r, err := getTime(ctx, q, orgID, id)
	if err != nil {
		return TimeEntry{}, err
	}
	return toTime(timeRow(r)), nil
}

// GetTime returns a time entry that is not deleted.
func (s *Service) GetTime(ctx context.Context, orgID, id string, acc Access) (TimeEntry, error) {
	out, err := readTime(ctx, s.DB.Queries(), orgID, id)
	if err == nil && (out.Deleted || !acc.allows(out.User.ID)) {
		return TimeEntry{}, ErrNotFound
	}
	return out, err
}

func zoneByName(name string) (*time.Location, error) {
	if name == "" || strings.EqualFold(name, "local") {
		return nil, fieldErr("timezone", "invalid")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fieldErr("timezone", "invalid")
	}
	return loc, nil
}

func checkClock(field, s string) error {
	if s == "" {
		return fieldErr(field, "required")
	}
	if _, _, ok := timing.ParseClock(s); !ok {
		return fieldErr(field, "invalid")
	}
	return nil
}

func checkMinutes(n int64) error {
	if n < 1 || n > 1440 {
		return fieldErr("duration_minutes", "range")
	}
	return nil
}

// compute fills the duration of a start/end entry from its times.
func (t *timeState) compute(date timing.Civil) error {
	loc, err := zoneByName(t.zone.String)
	if err != nil {
		return err
	}
	n, err := timing.Minutes(date, t.start.String, t.end.String, t.nextDay.Int64 == 1, loc)
	switch {
	case errors.Is(err, timing.ErrStartNonexistent):
		return fieldErr("start_time", "nonexistent")
	case errors.Is(err, timing.ErrEndNonexistent):
		return fieldErr("end_time", "nonexistent")
	case errors.Is(err, timing.ErrEndNotAfterStart):
		return fieldErr("end_time", "not_after_start")
	case errors.Is(err, timing.ErrRange):
		return fieldErr("duration_minutes", "range")
	case err != nil:
		return err
	}
	t.minutes = int64(n)
	return nil
}

// setClock switches t to start/end mode. The zone is checked after the times.
func (t *timeState) setClock(start, end string, nextDay bool, zone string) error {
	if err := checkClock("start_time", start); err != nil {
		return err
	}
	if err := checkClock("end_time", end); err != nil {
		return err
	}
	if _, err := zoneByName(zone); err != nil {
		return err
	}
	t.start, t.end, t.zone = nullStr(start), nullStr(end), nullStr(zone)
	t.nextDay = sql.NullInt64{Int64: boolInt(nextDay), Valid: true}
	return nil
}

func (t *timeState) setDuration(n int64) error {
	if err := checkMinutes(n); err != nil {
		return err
	}
	t.minutes = n
	t.start, t.end, t.zone, t.nextDay = sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullInt64{}
	return nil
}

// createTiming applies the timing of a create body.
func (t *timeState) createTiming(org Org, date timing.Civil, f TimeFields) error {
	duration, start, end := given(f.DurationMinutes), given(f.StartTime), given(f.EndTime)
	switch {
	case duration && (start || end):
		return fieldErr("duration_minutes", "exclusive")
	case !duration && !start && !end:
		return fieldErr("duration_minutes", "required")
	case start && !end:
		return fieldErr("end_time", "required")
	case end && !start:
		return fieldErr("start_time", "required")
	}
	if duration {
		if given(f.EndNextDay) {
			return fieldErr("end_next_day", "exclusive")
		}
		if given(f.Timezone) {
			return fieldErr("timezone", "exclusive")
		}
		return t.setDuration(f.DurationMinutes.Value)
	}
	zone := org.Timezone
	if given(f.Timezone) {
		zone = f.Timezone.Value
	}
	if err := t.setClock(f.StartTime.Value, f.EndTime.Value, f.EndNextDay.Value, zone); err != nil {
		return err
	}
	return t.compute(date)
}

// patchTiming applies the timing of a PATCH body to t, the stored values.
func (t *timeState) patchTiming(org Org, date timing.Civil, dateChanged bool, f TimeFields) error {
	duration, start, end := f.DurationMinutes.Set, f.StartTime.Set, f.EndTime.Set
	switch {
	case duration && (start || end):
		return fieldErr("duration_minutes", "exclusive")
	case start && !end:
		return fieldErr("end_time", "required")
	case end && !start:
		return fieldErr("start_time", "required")
	case !start && f.EndNextDay.Set:
		return fieldErr("end_next_day", "exclusive")
	case !start && f.Timezone.Set:
		return fieldErr("timezone", "exclusive")
	}
	switch {
	case duration:
		n, err := patched("duration_minutes", f.DurationMinutes, t.minutes)
		if err != nil {
			return err
		}
		return t.setDuration(n)
	case start:
		from, err := patched("start_time", f.StartTime, "")
		if err != nil {
			return err
		}
		if err := checkClock("start_time", from); err != nil {
			return err
		}
		to, err := patched("end_time", f.EndTime, "")
		if err != nil {
			return err
		}
		if err := checkClock("end_time", to); err != nil {
			return err
		}
		nextDay, err := patched("end_next_day", f.EndNextDay, false)
		if err != nil {
			return err
		}
		zone := org.Timezone
		if t.zone.Valid {
			zone = t.zone.String
		}
		if zone, err = patched("timezone", f.Timezone, zone); err != nil {
			return err
		}
		before := *t
		if err := t.setClock(from, to, nextDay, zone); err != nil {
			return err
		}
		if !dateChanged && t.start == before.start && t.end == before.end && t.zone == before.zone && t.nextDay == before.nextDay {
			return nil // the same timing keeps the stored duration
		}
		return t.compute(date)
	case dateChanged && t.start.Valid:
		return t.compute(date)
	}
	return nil
}

func resolveTime(ctx context.Context, q *dbq.Queries, orgID, projectID, workTypeID string, entry *bool) (bool, error) {
	p, err := q.GetProject(ctx, dbq.GetProjectParams{OrganizationID: orgID, ID: projectID})
	if err != nil {
		return false, err
	}
	var rule *bool
	r, err := q.GetProjectRule(ctx, dbq.GetProjectRuleParams{OrganizationID: orgID, ProjectID: projectID, WorkTypeID: workTypeID})
	switch {
	case err == nil:
		v := r == 1
		rule = &v
	case !errors.Is(err, sql.ErrNoRows):
		return false, err
	}
	return billability.ResolveTime(p.TimeBillableDefault == 1, rule, entry), nil
}

// newTime validates a create body in the documented field order.
func newTime(ctx context.Context, q *dbq.Queries, org Org, a catalog.Actor, f TimeFields) (timeState, error) {
	var t timeState
	var err error
	t.userID = a.UserID
	if given(f.UserID) {
		t.userID = f.UserID.Value
	}
	if err = checkMember(ctx, q, org.ID, t.userID); err != nil {
		return t, err
	}
	if t.projectID, err = required("project_id", f.ProjectID); err != nil {
		return t, err
	}
	if err = checkProject(ctx, q, org.ID, t.projectID); err != nil {
		return t, err
	}
	if t.workTypeID, err = required("work_type_id", f.WorkTypeID); err != nil {
		return t, err
	}
	if err = checkWorkType(ctx, q, org.ID, t.workTypeID); err != nil {
		return t, err
	}
	if t.workDate, err = required("work_date", f.WorkDate); err != nil {
		return t, err
	}
	date, err := parseDate(t.workDate)
	if err != nil {
		return t, err
	}
	if err = t.createTiming(org, date, f); err != nil {
		return t, err
	}
	description, err := required("description", f.Description)
	if err != nil {
		return t, err
	}
	if t.description, err = cleanDescription(description); err != nil {
		return t, err
	}
	entry := override(f.BillableOverride)
	t.override = nullBool(entry)
	t.billable, err = resolveTime(ctx, q, org.ID, t.projectID, t.workTypeID, entry)
	return t, err
}

func insertTime(ctx context.Context, q *dbq.Queries, now time.Time, orgID string, a catalog.Actor, t timeState) (TimeEntry, error) {
	id := ids.New()
	if err := q.InsertTimeEntry(ctx, dbq.InsertTimeEntryParams{ID: id, OrganizationID: orgID, UserID: t.userID, ProjectID: t.projectID,
		WorkTypeID: t.workTypeID, WorkDate: t.workDate, DurationMinutes: t.minutes, StartTime: t.start, EndTime: t.end, EndNextDay: t.nextDay,
		Timezone: t.zone, Description: t.description, SearchKey: strings.ToLower(t.description), BillableOverride: t.override,
		IsBillable: boolInt(t.billable), At: stamp(now), Actor: a.UserID, Source: a.Source}); err != nil {
		return TimeEntry{}, err
	}
	if err := record(ctx, q, now, orgID, a, audit.TimeEntryCreated, resourceTime, id, catalog.Created(t.fields())); err != nil {
		return TimeEntry{}, err
	}
	return readTime(ctx, q, orgID, id)
}

// CreateTime registers time. With idem, a repeated request returns the stored
// response and the entry is zero.
func (s *Service) CreateTime(ctx context.Context, org Org, a catalog.Actor, f TimeFields, idem *Idempotency) (TimeEntry, *Stored, error) {
	if err := ownUser(a, f.UserID); err != nil {
		return TimeEntry{}, nil, err // before a stored response can be replayed
	}
	now := s.now()
	return create(ctx, s, idem, now, func(q *dbq.Queries) (TimeEntry, error) {
		t, err := newTime(ctx, q, org, a, f)
		if err != nil {
			return TimeEntry{}, err
		}
		return insertTime(ctx, q, now, org.ID, a, t)
	})
}

// UpdateTime changes a time entry; fields that are not sent stay unchanged.
func (s *Service) UpdateTime(ctx context.Context, org Org, id string, a catalog.Actor, version int64, f TimeFields) (TimeEntry, error) {
	now := s.now()
	var out TimeEntry
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getTime(ctx, q, org.ID, id)
		if err != nil {
			return err
		}
		if cur.DeletedAt.Valid {
			return ErrNotFound
		}
		if err := ownEntry(a, cur.UserID); err != nil {
			return err
		}
		if err := ownUser(a, f.UserID); err != nil {
			return err
		}
		if err := checkWrite(cur.Version, version, cur.ProcessedAt); err != nil {
			return err
		}
		before := timeState{userID: cur.UserID, projectID: cur.ProjectID, workTypeID: cur.WorkTypeID, workDate: cur.WorkDate,
			minutes: cur.DurationMinutes, start: cur.StartTime, end: cur.EndTime, zone: cur.Timezone, nextDay: cur.EndNextDay,
			description: cur.Description, override: cur.BillableOverride, billable: cur.IsBillable == 1}
		t := before
		if t.userID, err = patchedRef("user_id", f.UserID, t.userID, func(v string) error { return checkMember(ctx, q, org.ID, v) }); err != nil {
			return err
		}
		if t.projectID, err = patchedRef("project_id", f.ProjectID, t.projectID, func(v string) error { return checkProject(ctx, q, org.ID, v) }); err != nil {
			return err
		}
		if t.workTypeID, err = patchedRef("work_type_id", f.WorkTypeID, t.workTypeID, func(v string) error { return checkWorkType(ctx, q, org.ID, v) }); err != nil {
			return err
		}
		if t.workDate, err = patched("work_date", f.WorkDate, t.workDate); err != nil {
			return err
		}
		date, err := parseDate(t.workDate)
		if err != nil {
			return err
		}
		if err := t.patchTiming(org, date, t.workDate != before.workDate, f); err != nil {
			return err
		}
		if t.description, err = patchedText("description", f.Description, t.description, cleanDescription); err != nil {
			return err
		}
		// A sent override wins (null resets to the current rules); without one,
		// only a changed project or work type resolves again.
		reresolve := !t.override.Valid && (t.projectID != before.projectID || t.workTypeID != before.workTypeID)
		if f.BillableOverride.Set {
			t.override = nullBool(override(f.BillableOverride))
			reresolve = true
		}
		if reresolve {
			if t.billable, err = resolveTime(ctx, q, org.ID, t.projectID, t.workTypeID, boolPtr(t.override)); err != nil {
				return err
			}
		}
		if changes := catalog.Diff(before.fields(), t.fields()); changes != nil {
			if err := q.UpdateTimeEntry(ctx, dbq.UpdateTimeEntryParams{UserID: t.userID, ProjectID: t.projectID, WorkTypeID: t.workTypeID,
				WorkDate: t.workDate, DurationMinutes: t.minutes, StartTime: t.start, EndTime: t.end, EndNextDay: t.nextDay, Timezone: t.zone,
				Description: t.description, SearchKey: strings.ToLower(t.description), BillableOverride: t.override, IsBillable: boolInt(t.billable),
				At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: org.ID, ID: id}); err != nil {
				return err
			}
			if err := record(ctx, q, now, org.ID, a, audit.TimeEntryUpdated, resourceTime, id, changes); err != nil {
				return err
			}
		}
		out, err = readTime(ctx, q, org.ID, id)
		return err
	})
	if err != nil {
		return TimeEntry{}, err
	}
	return out, nil
}

// DeleteTime soft-deletes a time entry.
func (s *Service) DeleteTime(ctx context.Context, orgID, id string, a catalog.Actor, version int64) (TimeEntry, error) {
	return s.setTimeDeleted(ctx, orgID, id, a, version, true)
}

// RestoreTime brings a deleted time entry back.
func (s *Service) RestoreTime(ctx context.Context, orgID, id string, a catalog.Actor, version int64) (TimeEntry, error) {
	return s.setTimeDeleted(ctx, orgID, id, a, version, false)
}

func (s *Service) setTimeDeleted(ctx context.Context, orgID, id string, a catalog.Actor, version int64, deleted bool) (TimeEntry, error) {
	if a.TokenID != "" {
		return TimeEntry{}, ErrForbidden
	}
	now := s.now()
	var out TimeEntry
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getTime(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkWrite(cur.Version, version, cur.ProcessedAt); err != nil {
			return err
		}
		if cur.DeletedAt.Valid != deleted {
			params := dbq.SetTimeEntryDeletedParams{At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}
			action := audit.TimeEntryRestored
			if deleted {
				params.DeletedAt, params.DeletedBy = nullStr(stamp(now)), nullStr(a.UserID)
				action = audit.TimeEntryDeleted
			}
			if err := q.SetTimeEntryDeleted(ctx, params); err != nil {
				return err
			}
			if err := record(ctx, q, now, orgID, a, action, resourceTime, id, nil); err != nil {
				return err
			}
		}
		out, err = readTime(ctx, q, orgID, id)
		return err
	})
	if err != nil {
		return TimeEntry{}, err
	}
	return out, nil
}
