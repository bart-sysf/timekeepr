package mcpserver

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

const (
	defaultSearchLimit = 25
	maxSearchLimit     = 100
	maxSearchRunes     = 100
)

// timePart are the arguments of a new time entry.
type timePart struct {
	ProjectID       string       `json:"project_id" jsonschema:"ID from list_projects"`
	WorkTypeID      string       `json:"work_type_id" jsonschema:"ID from list_work_types"`
	WorkDate        string       `json:"work_date" jsonschema:"calendar date YYYY-MM-DD in the organization's timezone"`
	DurationMinutes *int64       `json:"duration_minutes,omitempty" jsonschema:"whole minutes 1-1440; omit when start_time and end_time are given"`
	StartTime       *string      `json:"start_time,omitempty" jsonschema:"local start HH:MM"`
	EndTime         *string      `json:"end_time,omitempty" jsonschema:"local end HH:MM"`
	EndNextDay      *bool        `json:"end_next_day,omitempty" jsonschema:"true when end_time is on the day after work_date"`
	Timezone        *string      `json:"timezone,omitempty" jsonschema:"IANA zone; defaults to the organization's"`
	Description     string       `json:"description" jsonschema:"what was done; required"`
	Billable        *Billability `json:"billable,omitempty" jsonschema:"omit to use the project's rule"`
}

func (in timePart) fields() entries.TimeFields {
	return entries.TimeFields{ProjectID: set(in.ProjectID), WorkTypeID: set(in.WorkTypeID), WorkDate: set(in.WorkDate),
		DurationMinutes: opt(in.DurationMinutes), StartTime: opt(in.StartTime), EndTime: opt(in.EndTime), EndNextDay: opt(in.EndNextDay),
		Timezone: opt(in.Timezone), Description: set(in.Description), BillableOverride: override(in.Billable)}
}

// mileagePart are the arguments of a new mileage entry.
type mileagePart struct {
	ProjectID      *string      `json:"project_id,omitempty" jsonschema:"ID from list_projects; may be omitted when the route has a default project"`
	RouteID        *string      `json:"route_id,omitempty" jsonschema:"ID from list_routes; fills the origin, destination, distance and project that are omitted"`
	WorkDate       string       `json:"work_date" jsonschema:"calendar date YYYY-MM-DD in the organization's timezone"`
	DistanceMeters *int64       `json:"distance_meters,omitempty" jsonschema:"total distance driven in meters, for a return trip the round trip; omit only with route_id"`
	Origin         *string      `json:"origin,omitempty" jsonschema:"where the trip started; required without route_id"`
	Destination    *string      `json:"destination,omitempty" jsonschema:"where the trip went; required without route_id"`
	ReturnTrip     *bool        `json:"return_trip,omitempty" jsonschema:"true for a round trip; doubles a route's one-way distance when distance_meters is omitted, never a given distance"`
	Purpose        string       `json:"purpose" jsonschema:"business reason for the trip; required"`
	Billable       *Billability `json:"billable,omitempty" jsonschema:"omit to use the project's rule"`
}

func (in mileagePart) fields() entries.MileageCreate {
	return entries.MileageCreate{RouteID: opt(in.RouteID), MileageFields: entries.MileageFields{ProjectID: opt(in.ProjectID),
		WorkDate: set(in.WorkDate), DistanceMeters: opt(in.DistanceMeters), Origin: opt(in.Origin), Destination: opt(in.Destination),
		ReturnTrip: opt(in.ReturnTrip), Purpose: set(in.Purpose), BillableOverride: override(in.Billable)}}
}

type registerTimeIn struct {
	timePart
	IdempotencyKey string `json:"idempotency_key" jsonschema:"unique per intended entry; reuse it only to retry the same call"`
}

type registerMileageIn struct {
	mileagePart
	IdempotencyKey string `json:"idempotency_key" jsonschema:"unique per intended entry; reuse it only to retry the same call"`
}

type registerWorkIn struct {
	Time           timePart    `json:"time" jsonschema:"the time entry"`
	Mileage        mileagePart `json:"mileage" jsonschema:"the trip"`
	IdempotencyKey string      `json:"idempotency_key" jsonschema:"unique per intended registration; reuse it only to retry the same call"`
}

type timeOut struct {
	Entry    entries.TimeEntry `json:"entry"`
	Replayed bool              `json:"replayed"`
}

type mileageOut struct {
	Entry    entries.MileageEntry `json:"entry"`
	Replayed bool                 `json:"replayed"`
}

type workOut struct {
	TimeEntry    entries.TimeEntry    `json:"time_entry"`
	MileageEntry entries.MileageEntry `json:"mileage_entry"`
	Replayed     bool                 `json:"replayed"`
}

type updatedTimeOut struct {
	Entry entries.TimeEntry `json:"entry"`
}

type updatedMileageOut struct {
	Entry entries.MileageEntry `json:"entry"`
}

type searchEntriesIn struct {
	Query    *string `json:"query,omitempty" jsonschema:"text in descriptions, purposes, origins, destinations, project and customer names; at most 100 characters"`
	DateFrom string  `json:"date_from" jsonschema:"first work date YYYY-MM-DD"`
	DateTo   string  `json:"date_to" jsonschema:"last work date YYYY-MM-DD; the period covers at most 366 days"`
	Kind     *string `json:"kind,omitempty" jsonschema:"time or mileage; omit for both"`
	UserID   *string `json:"user_id,omitempty" jsonschema:"one member; an agent token reads only its owner"`
	Limit    *int    `json:"limit,omitempty" jsonschema:"page size 1-100, default 25"`
	Offset   *int    `json:"offset,omitempty" jsonschema:"entries to skip; use next_offset of the previous page"`
}

type updateTimeIn struct {
	ID              string             `json:"id" jsonschema:"ID of the time entry"`
	Version         int64              `json:"version" jsonschema:"version of the entry as last read"`
	ProjectID       *string            `json:"project_id,omitempty" jsonschema:"ID from list_projects"`
	WorkTypeID      *string            `json:"work_type_id,omitempty" jsonschema:"ID from list_work_types"`
	WorkDate        *string            `json:"work_date,omitempty" jsonschema:"calendar date YYYY-MM-DD"`
	DurationMinutes *int64             `json:"duration_minutes,omitempty" jsonschema:"whole minutes 1-1440; replaces start and end"`
	StartTime       *string            `json:"start_time,omitempty" jsonschema:"local start HH:MM; send with end_time"`
	EndTime         *string            `json:"end_time,omitempty" jsonschema:"local end HH:MM; send with start_time"`
	EndNextDay      *bool              `json:"end_next_day,omitempty" jsonschema:"true when end_time is on the day after work_date; only with start_time and end_time"`
	Timezone        *string            `json:"timezone,omitempty" jsonschema:"IANA zone; only with start_time and end_time"`
	Description     *string            `json:"description,omitempty" jsonschema:"what was done"`
	Billable        *BillabilityUpdate `json:"billable,omitempty" jsonschema:"default removes the override and follows the project's rule"`
}

type updateMileageIn struct {
	ID             string             `json:"id" jsonschema:"ID of the mileage entry"`
	Version        int64              `json:"version" jsonschema:"version of the entry as last read"`
	ProjectID      *string            `json:"project_id,omitempty" jsonschema:"ID from list_projects"`
	WorkDate       *string            `json:"work_date,omitempty" jsonschema:"calendar date YYYY-MM-DD"`
	DistanceMeters *int64             `json:"distance_meters,omitempty" jsonschema:"total distance driven in meters, for a return trip the round trip"`
	Origin         *string            `json:"origin,omitempty" jsonschema:"where the trip started"`
	Destination    *string            `json:"destination,omitempty" jsonschema:"where the trip went"`
	ReturnTrip     *bool              `json:"return_trip,omitempty" jsonschema:"true for a round trip; does not change the distance"`
	Purpose        *string            `json:"purpose,omitempty" jsonschema:"business reason for the trip"`
	Billable       *BillabilityUpdate `json:"billable,omitempty" jsonschema:"default removes the override and follows the project's rule"`
}

// errEmptyUpdate answers an update that names nothing to change.
var errEmptyUpdate = &catalog.FieldError{Field: "id", Code: "empty"}

func (d Deps) addEntryTools(s *mcp.Server) {
	addTool(d, s, "register_time", "Register a time entry for the token owner by duration or start and end time.", writes, d.registerTime)
	addTool(d, s, "register_mileage", "Register a business trip for the token owner, optionally from a route.", writes, d.registerMileage)
	addTool(d, s, "register_work", "Register a time entry and a trip together; both are created or neither.", writes, d.registerWork)
	addTool(d, s, "search_entries", "Find entries by text within a date range of at most 366 days.", reads, d.searchEntries)
	addTool(d, s, "update_time_entry", "Correct an unprocessed time entry by ID and expected version.", writes, d.updateTime)
	addTool(d, s, "update_mileage_entry", "Correct an unprocessed mileage entry by ID and expected version.", writes, d.updateMileage)
}

func (d Deps) registerTime(ctx context.Context, c call, in registerTimeIn) (timeOut, error) {
	return register(ctx, c, "register_time", in.IdempotencyKey, in.timePart,
		func(ctx context.Context, idem *entries.Idempotency) (entries.TimeEntry, *entries.Stored, error) {
			return d.Entries.CreateTime(ctx, c.entryOrg(), c.actor, in.fields(), idem)
		},
		func(e entries.TimeEntry) timeOut { return timeOut{Entry: e} },
		func(out *timeOut) { out.Replayed = true })
}

func (d Deps) registerMileage(ctx context.Context, c call, in registerMileageIn) (mileageOut, error) {
	return register(ctx, c, "register_mileage", in.IdempotencyKey, in.mileagePart,
		func(ctx context.Context, idem *entries.Idempotency) (entries.MileageEntry, *entries.Stored, error) {
			return d.Entries.CreateMileage(ctx, c.org.ID, c.actor, in.fields(), idem)
		},
		func(e entries.MileageEntry) mileageOut { return mileageOut{Entry: e} },
		func(out *mileageOut) { out.Replayed = true })
}

func (d Deps) registerWork(ctx context.Context, c call, in registerWorkIn) (workOut, error) {
	key := in.IdempotencyKey
	in.IdempotencyKey = ""
	return register(ctx, c, "register_work", key, in,
		func(ctx context.Context, idem *entries.Idempotency) (entries.Registration, *entries.Stored, error) {
			t, m := in.Time.fields(), in.Mileage.fields()
			return d.Entries.Register(ctx, c.entryOrg(), c.actor, &t, &m, idem)
		},
		func(r entries.Registration) workOut {
			return workOut{TimeEntry: r.TimeEntry, MileageEntry: r.MileageEntry}
		},
		func(out *workOut) { out.Replayed = true })
}

func invalid(field, code string) error { return &catalog.FieldError{Field: field, Code: code} }

// memberFilter checks an optional user_id argument.
func memberFilter(userID *string) (string, error) {
	switch {
	case userID == nil:
		return "", nil
	case !ids.Valid(*userID):
		return "", invalid("user_id", "invalid")
	}
	return *userID, nil
}

// searchParams validates the arguments of a search.
func searchParams(in searchEntriesIn) (entries.ListParams, error) {
	p := entries.ListParams{Filter: entries.Filter{DateFrom: in.DateFrom, DateTo: in.DateTo}, Limit: defaultSearchLimit}
	if err := entries.CheckPeriod(in.DateFrom, in.DateTo); err != nil {
		return p, err
	}
	if in.Kind != nil {
		if p.Kind = *in.Kind; p.Kind != entries.KindTime && p.Kind != entries.KindMileage {
			return p, invalid("kind", "invalid")
		}
	}
	var err error
	if p.UserID, err = memberFilter(in.UserID); err != nil {
		return p, err
	}
	if in.Limit != nil {
		if p.Limit = *in.Limit; p.Limit < 1 || p.Limit > maxSearchLimit {
			return p, invalid("limit", "range")
		}
	}
	if in.Offset != nil {
		if p.Offset = *in.Offset; p.Offset < 0 {
			return p, invalid("offset", "range")
		}
	}
	if in.Query != nil {
		if p.Query = strings.TrimSpace(*in.Query); utf8.RuneCountInString(p.Query) > maxSearchRunes {
			return p, invalid("query", "range")
		}
	}
	return p, nil
}

func (d Deps) searchEntries(ctx context.Context, c call, in searchEntriesIn) (entries.Page, error) {
	p, err := searchParams(in)
	if err != nil {
		return entries.Page{}, err
	}
	return d.Entries.List(ctx, c.org.ID, c.acc, p)
}

func (d Deps) updateTime(ctx context.Context, c call, in updateTimeIn) (updatedTimeOut, error) {
	if in.ProjectID == nil && in.WorkTypeID == nil && in.WorkDate == nil && in.DurationMinutes == nil && in.StartTime == nil &&
		in.EndTime == nil && in.EndNextDay == nil && in.Timezone == nil && in.Description == nil && in.Billable == nil {
		return updatedTimeOut{}, errEmptyUpdate
	}
	entry, err := d.Entries.UpdateTime(ctx, c.entryOrg(), in.ID, c.actor, in.Version, entries.TimeFields{
		ProjectID: opt(in.ProjectID), WorkTypeID: opt(in.WorkTypeID), WorkDate: opt(in.WorkDate), DurationMinutes: opt(in.DurationMinutes),
		StartTime: opt(in.StartTime), EndTime: opt(in.EndTime), EndNextDay: opt(in.EndNextDay), Timezone: opt(in.Timezone),
		Description: opt(in.Description), BillableOverride: overrideUpdate(in.Billable)})
	return updatedTimeOut{entry}, err
}

func (d Deps) updateMileage(ctx context.Context, c call, in updateMileageIn) (updatedMileageOut, error) {
	if in.ProjectID == nil && in.WorkDate == nil && in.DistanceMeters == nil && in.Origin == nil && in.Destination == nil &&
		in.ReturnTrip == nil && in.Purpose == nil && in.Billable == nil {
		return updatedMileageOut{}, errEmptyUpdate
	}
	entry, err := d.Entries.UpdateMileage(ctx, c.org.ID, in.ID, c.actor, in.Version, entries.MileageFields{
		ProjectID: opt(in.ProjectID), WorkDate: opt(in.WorkDate), DistanceMeters: opt(in.DistanceMeters), Origin: opt(in.Origin),
		Destination: opt(in.Destination), ReturnTrip: opt(in.ReturnTrip), Purpose: opt(in.Purpose), BillableOverride: overrideUpdate(in.Billable)})
	return updatedMileageOut{entry}, err
}
