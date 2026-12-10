// Package catalog holds the organization master data that time and mileage
// registration needs: customers, projects, work types, per-project work-type
// rules and frequent routes. Every operation takes an explicit organization
// ID, checks the record version on writes and records one audit event in the
// same transaction.
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// Errors the API maps to responses.
var (
	ErrNotFound                  = errors.New("catalog: not found")
	ErrNameTaken                 = errors.New("catalog: name taken")
	ErrVersionConflict           = errors.New("catalog: version conflict")
	ErrCustomerHasActiveProjects = errors.New("catalog: customer has active projects")
	ErrCustomerArchived          = errors.New("catalog: customer archived")
	ErrProjectArchived           = errors.New("catalog: project archived")
	ErrWorkTypeArchived          = errors.New("catalog: work type archived")
	ErrRouteArchived             = errors.New("catalog: route archived")
	ErrProjectHasEntries         = errors.New("catalog: project has entries")
)

// FieldError names one invalid request field.
type FieldError struct{ Field, Code string }

func (e *FieldError) Error() string { return "catalog: " + e.Field + " " + e.Code }

func fieldErr(field, code string) error { return &FieldError{Field: field, Code: code} }

// Actor is who makes a change and through which interface.
type Actor struct {
	UserID, Source string
	// TokenID is the API token that made the request; empty for a session.
	TokenID string
	// ReadAll is read only with a TokenID: the token may read other users' entries.
	ReadAll bool
}

// AuditToken is the token an audit event records, nil for a session.
func (a Actor) AuditToken() *string {
	if a.TokenID == "" {
		return nil
	}
	return &a.TokenID
}

// Service reads and writes the catalog.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Opt is an optional JSON field that distinguishes omitted from null.
type Opt[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON records that the field was present and whether it was null.
func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

// Status values for list filters.
const (
	StatusActive   = "active"
	StatusArchived = "archived"
	StatusAll      = "all"
)

// ListParams are the shared list options. Limit is 1–500.
type ListParams struct {
	Status string
	Limit  int
	Offset int
}

func (p ListParams) status() string {
	if p.Status == "" {
		return StatusActive
	}
	return p.Status
}

func (p ListParams) limit() int64 {
	if p.Limit <= 0 {
		return 500
	}
	return int64(p.Limit)
}

// page trims the extra row fetched to detect a next page.
func page[T any](rows []T, p ListParams) ([]T, *int) {
	limit := int(p.limit())
	if len(rows) > limit {
		next := p.Offset + limit
		return rows[:limit], &next
	}
	return rows, nil
}

func nameKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// cleanLine trims s and checks 1..max runes without control characters.
func cleanLine(field, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return "", fieldErr(field, "required")
	}
	if n > max || strings.ContainsFunc(s, unicode.IsControl) {
		return "", fieldErr(field, "invalid")
	}
	return s, nil
}

func validateName(s string) (string, error) { return cleanLine("name", s, 100) }

// cleanText trims s and checks at most max runes. Newlines are allowed.
func cleanText(field, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return "", fieldErr(field, "invalid")
	}
	return s, nil
}

// CheckVersion returns ErrVersionConflict when the sent version is stale.
func CheckVersion(stored, sent int64) error {
	if stored != sent {
		return ErrVersionConflict
	}
	return nil
}

func stamp(t time.Time) string { return t.UTC().Format(database.TimeLayout) }

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// mapWrite turns a unique-index violation into ErrNameTaken.
func mapWrite(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrNameTaken
	}
	return err
}

func nullStr(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	return &n.String
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// refAny returns a value for audit maps: the ID or nil.
func refAny(n sql.NullString) any {
	if !n.Valid {
		return nil
	}
	return n.String
}

func (s *Service) record(ctx context.Context, q *dbq.Queries, now time.Time, orgID string, a Actor, action, resourceType, resourceID string, changes map[string]any) error {
	return audit.Record(ctx, q, now, audit.Event{
		OrganizationID: &orgID,
		ActorUserID:    &a.UserID,
		ActorKind:      audit.ActorUser,
		Source:         a.Source,
		Action:         action,
		ResourceType:   resourceType,
		ResourceID:     &resourceID,
		Changes:        changes,
		TokenID:        a.AuditToken(),
	})
}

// Created builds the changes of a create event.
func Created(after map[string]any) map[string]any {
	return map[string]any{"before": map[string]any{}, "after": after}
}

// Diff keeps only the fields that differ and returns nil when none do.
func Diff(before, after map[string]any) map[string]any {
	b, a := map[string]any{}, map[string]any{}
	for k, av := range after {
		if before[k] != av {
			b[k], a[k] = before[k], av
		}
	}
	if len(a) == 0 {
		return nil
	}
	return map[string]any{"before": b, "after": a}
}
