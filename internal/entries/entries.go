// Package entries registers time and mileage. Every operation takes an
// explicit organization ID, checks the record version on writes, refuses to
// change processed entries and records one audit event in the same
// transaction.
package entries

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/idempotency"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/timing"
)

// Errors the API maps to responses. Invalid fields are *catalog.FieldError.
var (
	ErrNotFound        = errors.New("entries: not found")
	ErrVersionConflict = catalog.ErrVersionConflict
	ErrProcessed       = errors.New("entries: entry is processed")
	ErrExportTooLarge  = errors.New("entries: export too large")
	ErrForbidden       = errors.New("entries: not allowed for this token")
)

// Entry kinds.
const (
	KindTime    = "time"
	KindMileage = "mileage"
)

// Entry states.
const (
	StateNonBillable = "non_billable"
	StateUnprocessed = "unprocessed"
	StateProcessed   = "processed"
	// StateBillable only filters: processed and unprocessed together.
	StateBillable = "billable"
)

// Org is the organization an operation runs in. Timezone is the default zone
// of start/end times.
type Org struct{ ID, Timezone string }

// Service reads and writes entries.
type Service struct {
	DB  *database.DB
	Now func() time.Time
	// LargeReadWait is how long a large read waits for a place; 0 means 10
	// seconds. Only tests set it.
	LargeReadWait time.Duration

	large largeReads
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Today is the current date in the zone, or in UTC when the zone is unknown.
func (s *Service) Today(zone string) string {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return s.now().In(loc).Format(time.DateOnly)
}

// Ref is a catalog record shown inside an entry.
type Ref struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

// UserRef is the member who did the work.
type UserRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

// Item is a TimeEntry or a MileageEntry.
type Item interface{ entry() }

// Idempotency makes a write repeatable. Render turns the result into the
// response body that is stored and replayed with Status, 201 when zero.
type Idempotency struct {
	Scope  idempotency.Scope
	Digest string
	Status int
	Render func(any) ([]byte, error)
}

// Stored is the response of an idempotent write.
type Stored struct {
	idempotency.Result
	Replayed bool
}

// create runs write in one transaction. With idem, a stored response is
// returned without running write, and a new one is stored with the change.
func create[T any](ctx context.Context, s *Service, idem *Idempotency, now time.Time, write func(*dbq.Queries) (T, error)) (T, *Stored, error) {
	var out T
	var stored *Stored
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if idem != nil {
			prior, err := idempotency.Lookup(ctx, q, idem.Scope, idem.Digest, now)
			if err != nil {
				return err
			}
			if prior != nil {
				stored = &Stored{Result: *prior, Replayed: true}
				return nil
			}
		}
		v, err := write(q)
		if err != nil {
			return err
		}
		out = v
		if idem == nil {
			return nil
		}
		body, err := idem.Render(v)
		if err != nil {
			return err
		}
		stored = &Stored{Result: idempotency.Result{Status: cmp.Or(idem.Status, 201), Body: body}}
		return idempotency.Store(ctx, q, idem.Scope, idem.Digest, stored.Status, body, now)
	})
	if err != nil {
		var zero T
		return zero, nil, err
	}
	return out, stored, nil
}

func record(ctx context.Context, q *dbq.Queries, now time.Time, orgID string, a catalog.Actor, action, resourceType, resourceID string, changes map[string]any) error {
	return audit.Record(ctx, q, now, audit.Event{OrganizationID: &orgID, ActorUserID: &a.UserID, ActorKind: audit.ActorUser, Source: a.Source,
		Action: action, ResourceType: resourceType, ResourceID: &resourceID, Changes: changes, TokenID: a.AuditToken()})
}

// checkWrite applies the checks that precede any change of an existing entry.
func checkWrite(stored, sent int64, processedAt sql.NullString) error {
	if err := catalog.CheckVersion(stored, sent); err != nil {
		return err
	}
	if processedAt.Valid {
		return ErrProcessed
	}
	return nil
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func fieldErr(field, code string) error { return &catalog.FieldError{Field: field, Code: code} }

// prefixed names the field of a registration part, such as time.description.
func prefixed(prefix string, err error) error {
	var fe *catalog.FieldError
	if errors.As(err, &fe) {
		return fieldErr(prefix+"."+fe.Field, fe.Code)
	}
	return err
}

// given reports whether a create body carries a value; null counts as omitted.
func given[T any](o catalog.Opt[T]) bool { return o.Set && !o.Null }

// required returns the value of a field a create cannot do without.
func required(field string, o catalog.Opt[string]) (string, error) {
	if !given(o) || o.Value == "" {
		return "", fieldErr(field, "required")
	}
	return o.Value, nil
}

// patched returns the value of a PATCH field that cannot be null.
func patched[T any](field string, o catalog.Opt[T], cur T) (T, error) {
	if !o.Set {
		return cur, nil
	}
	if o.Null {
		return cur, fieldErr(field, "invalid")
	}
	return o.Value, nil
}

// patchedRef is patched for a reference: an unchanged one is accepted even
// when it is no longer available, a new one is checked.
func patchedRef(field string, o catalog.Opt[string], cur string, check func(string) error) (string, error) {
	v, err := patched(field, o, cur)
	if err != nil || v == cur {
		return cur, err
	}
	if v == "" {
		return cur, fieldErr(field, "required")
	}
	return v, check(v)
}

// patchedText is patched for a text, which clean validates when it was sent.
func patchedText(field string, o catalog.Opt[string], cur string, clean func(string) (string, error)) (string, error) {
	v, err := patched(field, o, cur)
	if err != nil || !o.Set || v == cur {
		return cur, err
	}
	return clean(v)
}

// cleanText trims s and checks 1..max runes without control characters,
// except newlines when multiline.
func cleanText(field, s string, max int, multiline bool) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fieldErr(field, "required")
	}
	control := func(r rune) bool { return unicode.IsControl(r) && (!multiline || r != '\n') }
	if utf8.RuneCountInString(s) > max || strings.ContainsFunc(s, control) {
		return "", fieldErr(field, "invalid")
	}
	return s, nil
}

func cleanDescription(s string) (string, error) { return cleanText("description", s, 2000, true) }
func cleanPurpose(s string) (string, error)     { return cleanText("purpose", s, 500, true) }
func cleanOrigin(s string) (string, error)      { return cleanText("origin", s, 200, false) }
func cleanDestination(s string) (string, error) { return cleanText("destination", s, 200, false) }

func parseDate(s string) (timing.Civil, error) {
	if s == "" {
		return timing.Civil{}, fieldErr("work_date", "required")
	}
	d, ok := timing.ParseDate(s)
	if !ok {
		return d, fieldErr("work_date", "invalid")
	}
	return d, nil
}

// The reference checks: a malformed ID is invalid; an unknown, foreign,
// archived, removed or disabled one is unavailable.

func available(field, id string, lookup func() (bool, error)) error {
	if id == "" {
		return fieldErr(field, "required")
	}
	if !ids.Valid(id) {
		return fieldErr(field, "invalid")
	}
	ok, err := lookup()
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !ok) {
		return fieldErr(field, "unavailable")
	}
	return err
}

func checkMember(ctx context.Context, q *dbq.Queries, orgID, id string) error {
	return available("user_id", id, func() (bool, error) {
		m, err := q.GetEntryMember(ctx, dbq.GetEntryMemberParams{OrganizationID: orgID, UserID: id})
		return !m.RemovedAt.Valid && !m.DisabledAt.Valid, err
	})
}

func checkProject(ctx context.Context, q *dbq.Queries, orgID, id string) error {
	return available("project_id", id, func() (bool, error) {
		p, err := q.GetProject(ctx, dbq.GetProjectParams{OrganizationID: orgID, ID: id})
		return !p.ArchivedAt.Valid, err
	})
}

func checkWorkType(ctx context.Context, q *dbq.Queries, orgID, id string) error {
	return available("work_type_id", id, func() (bool, error) {
		w, err := q.GetWorkType(ctx, dbq.GetWorkTypeParams{OrganizationID: orgID, ID: id})
		return !w.ArchivedAt.Valid, err
	})
}

// Conversions between stored and public values.

func stamp(t time.Time) string { return t.UTC().Format(database.TimeLayout) }

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func nullBool(b *bool) sql.NullInt64 {
	if b == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: boolInt(*b), Valid: true}
}

func boolPtr(n sql.NullInt64) *bool {
	if !n.Valid {
		return nil
	}
	b := n.Int64 == 1
	return &b
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	return &n.String
}

// auditString and auditBool give nil or the value, so audit maps compare by value.
func auditString(n sql.NullString) any {
	if !n.Valid {
		return nil
	}
	return n.String
}

func auditBool(n sql.NullInt64) any {
	if !n.Valid {
		return nil
	}
	return n.Int64 == 1
}

func state(isBillable int64, processedAt sql.NullString) string {
	switch {
	case isBillable == 0:
		return StateNonBillable
	case processedAt.Valid:
		return StateProcessed
	}
	return StateUnprocessed
}

func customerRef(id, name, archivedAt sql.NullString) *Ref {
	if !id.Valid {
		return nil
	}
	return &Ref{ID: id.String, Name: name.String, Archived: archivedAt.Valid}
}

// override applies a sent billable_override: null clears it.
func override(o catalog.Opt[bool]) *bool {
	if !given(o) {
		return nil
	}
	return &o.Value
}
