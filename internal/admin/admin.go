// Package admin provisions the owner, users, organizations and memberships.
// Only the CLI uses it: instance administration is never exposed over HTTP.
package admin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// Error kinds. Every failure the operator caused is an *Error whose message
// is shown after "timekeepr: "; anything else is a runtime failure.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrRule     = errors.New("rule violated")
)

// Error carries an operator-facing message and one of the kinds above.
type Error struct {
	Kind error
	Msg  string
}

func (e *Error) Error() string        { return e.Msg }
func (e *Error) Is(target error) bool { return target == e.Kind }

func ruleErr(format string, args ...any) error {
	return &Error{Kind: ErrRule, Msg: fmt.Sprintf(format, args...)}
}

// Service runs the provisioning commands against one database.
type Service struct {
	DB  *database.DB
	Now func() time.Time
}

// New returns a service with the real clock.
func New(db *database.DB) *Service { return &Service{DB: db, Now: time.Now} }

var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$`)

// Validation messages shown to the operator.
const (
	msgUsername = "invalid username; use 2-64 characters: a-z, 0-9, dot, underscore or hyphen, starting with a letter or digit"
	msgName     = "invalid name; use 1-100 characters without control characters"
	msgSlug     = "invalid slug; use 1-40 characters: a-z, 0-9 or hyphen, not starting or ending with a hyphen"
)

// CheckUsername canonicalizes and validates a username.
func CheckUsername(s string) (string, error) {
	c := auth.CanonicalUsername(s)
	if !auth.ValidUsername(c) {
		return "", ruleErr("%s", msgUsername)
	}
	return c, nil
}

// CheckName trims and validates a display or organization name.
func CheckName(s string) (string, error) {
	n := strings.TrimSpace(s)
	count := utf8.RuneCountInString(n)
	if !utf8.ValidString(n) || count < 1 || count > 100 || strings.IndexFunc(n, unicode.IsControl) >= 0 {
		return "", ruleErr("%s", msgName)
	}
	return n, nil
}

// CheckSlug validates an organization slug.
func CheckSlug(s string) error {
	if !slugPattern.MatchString(s) {
		return ruleErr("%s", msgSlug)
	}
	return nil
}

// CheckTimezone validates an IANA timezone name.
func CheckTimezone(tz string) error {
	if tz != "" && tz != "Local" {
		if _, err := time.LoadLocation(tz); err == nil {
			return nil
		}
	}
	return ruleErr("unknown timezone %s; use an IANA name such as Europe/Amsterdam", tz)
}

func stamp(t time.Time) string        { return t.UTC().Format(database.TimeLayout) }
func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func (s *Service) operator(action, resourceType string, resourceID, orgID *string, changes map[string]any) audit.Event {
	return audit.Event{OrganizationID: orgID, ActorKind: audit.ActorOperator, Source: audit.SourceCLI, Action: action,
		ResourceType: resourceType, ResourceID: resourceID, Changes: changes}
}

func (s *Service) newUser(ctx context.Context, username, displayName, password string, owner bool) (string, error) {
	username, err := CheckUsername(username)
	if err != nil {
		return "", err
	}
	if displayName, err = CheckName(displayName); err != nil {
		return "", err
	}
	if err := auth.ValidatePassword(password); err != nil {
		return "", &Error{Kind: ErrRule, Msg: err.Error()}
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return "", err
	}
	now := s.Now()
	id := ids.New()
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if owner {
			if existing, err := q.GetOwnerUsername(ctx); err == nil {
				return ruleErr("an owner already exists (%s)", existing)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		if _, err := q.GetUserByUsername(ctx, username); err == nil {
			return &Error{Kind: ErrConflict, Msg: fmt.Sprintf("username %s is taken", username)}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		isOwner := int64(0)
		if owner {
			isOwner = 1
		}
		if err := q.CreateUser(ctx, dbq.CreateUserParams{ID: id, Username: username, DisplayName: displayName,
			PasswordHash: nullStr(hash), IsOwner: isOwner, CreatedAt: stamp(now), UpdatedAt: stamp(now)}); err != nil {
			return err
		}
		action := audit.UserCreated
		if owner {
			action = audit.InstanceOwnerCreated
		}
		return audit.Record(ctx, q, now, s.operator(action, "user", &id, nil,
			map[string]any{"username": username, "display_name": displayName}))
	})
	if err != nil {
		return "", err
	}
	return username, nil
}

// InitOwner creates the single owner account and returns its username.
func (s *Service) InitOwner(ctx context.Context, username, displayName, password string) (string, error) {
	return s.newUser(ctx, username, displayName, password, true)
}

// CreateUser creates an enabled user and returns its canonical username.
func (s *Service) CreateUser(ctx context.Context, username, displayName, password string) (string, error) {
	return s.newUser(ctx, username, displayName, password, false)
}

func lookupUser(ctx context.Context, q *dbq.Queries, username string) (dbq.User, string, error) {
	canonical := auth.CanonicalUsername(username)
	u, err := q.GetUserByUsername(ctx, canonical)
	if errors.Is(err, sql.ErrNoRows) {
		return u, canonical, &Error{Kind: ErrNotFound, Msg: "no user " + canonical}
	}
	return u, canonical, err
}

func lookupOrg(ctx context.Context, q *dbq.Queries, slug string) (dbq.Organization, error) {
	o, err := q.GetOrganizationBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return o, &Error{Kind: ErrNotFound, Msg: "no organization " + slug}
	}
	return o, err
}

// Result reports what a state-changing command did.
type Result struct {
	Changed         bool
	SessionsRevoked int64
	TokensRevoked   int64
}

// SetPassword replaces a user's password and revokes all their sessions and
// API tokens.
func (s *Service) SetPassword(ctx context.Context, username, password string) (Result, error) {
	if err := auth.ValidatePassword(password); err != nil {
		return Result{}, &Error{Kind: ErrRule, Msg: err.Error()}
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return Result{}, err
	}
	now := s.Now()
	var res Result
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		u, _, err := lookupUser(ctx, q, username)
		if err != nil {
			return err
		}
		if err := q.SetPasswordHash(ctx, dbq.SetPasswordHashParams{PasswordHash: nullStr(hash), UpdatedAt: stamp(now), ID: u.ID}); err != nil {
			return err
		}
		n, err := q.RevokeUserSessions(ctx, dbq.RevokeUserSessionsParams{RevokedAt: nullStr(stamp(now)), UserID: u.ID})
		if err != nil {
			return err
		}
		revoked, err := tokens.RevokeUser(ctx, q, stamp(now), u.ID)
		if err != nil {
			return err
		}
		res = Result{Changed: true, SessionsRevoked: n, TokensRevoked: revoked}
		return audit.Record(ctx, q, now, s.operator(audit.UserPasswordSet, "user", &u.ID, nil,
			map[string]any{"sessions_revoked": n, "tokens_revoked": revoked}))
	})
	return res, err
}

// SetDisabled disables or enables a user. Disabling revokes their sessions and
// API tokens.
func (s *Service) SetDisabled(ctx context.Context, username string, disabled bool) (Result, error) {
	now := s.Now()
	var res Result
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		u, _, err := lookupUser(ctx, q, username)
		if err != nil {
			return err
		}
		if disabled && u.IsOwner == 1 {
			return ruleErr("the owner account cannot be disabled")
		}
		if u.DisabledAt.Valid == disabled {
			return nil
		}
		at := sql.NullString{}
		if disabled {
			at = nullStr(stamp(now))
		}
		if err := q.SetDisabledAt(ctx, dbq.SetDisabledAtParams{DisabledAt: at, UpdatedAt: stamp(now), ID: u.ID}); err != nil {
			return err
		}
		res.Changed = true
		if !disabled {
			return audit.Record(ctx, q, now, s.operator(audit.UserEnabled, "user", &u.ID, nil, nil))
		}
		n, err := q.RevokeUserSessions(ctx, dbq.RevokeUserSessionsParams{RevokedAt: nullStr(stamp(now)), UserID: u.ID})
		if err != nil {
			return err
		}
		revoked, err := tokens.RevokeUser(ctx, q, stamp(now), u.ID)
		if err != nil {
			return err
		}
		res.SessionsRevoked, res.TokensRevoked = n, revoked
		return audit.Record(ctx, q, now, s.operator(audit.UserDisabled, "user", &u.ID, nil,
			map[string]any{"sessions_revoked": n, "tokens_revoked": revoked}))
	})
	return res, err
}

// DeleteUser removes a user that has no history.
func (s *Service) DeleteUser(ctx context.Context, username string) error {
	now := s.Now()
	return s.DB.Tx(ctx, func(q *dbq.Queries) error {
		u, name, err := lookupUser(ctx, q, username)
		if err != nil {
			return err
		}
		if u.IsOwner == 1 {
			return ruleErr("the owner account cannot be deleted")
		}
		memberships, err := q.CountUserMemberships(ctx, u.ID)
		if err != nil {
			return err
		}
		sessions, err := q.CountUserSessions(ctx, u.ID)
		if err != nil {
			return err
		}
		events, err := q.CountUserAuditEvents(ctx, sql.NullString{String: u.ID, Valid: true})
		if err != nil {
			return err
		}
		if memberships+sessions+events > 0 {
			return ruleErr("user %s has history; disable the account instead", name)
		}
		if err := q.DeleteUser(ctx, u.ID); err != nil {
			return err
		}
		return audit.Record(ctx, q, now, s.operator(audit.UserDeleted, "user", &u.ID, nil, map[string]any{"username": name}))
	})
}

// UserRow is one line of `user list`.
type UserRow struct {
	Username, DisplayName string
	Owner, Disabled       bool
	Organizations         []string
}

// ListUsers returns every user sorted by username.
func (s *Service) ListUsers(ctx context.Context) ([]UserRow, error) {
	q := s.DB.Queries()
	users, err := q.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	slugs, err := q.ListActiveMembershipSlugs(ctx)
	if err != nil {
		return nil, err
	}
	byUser := map[string][]string{}
	for _, m := range slugs {
		byUser[m.UserID] = append(byUser[m.UserID], m.Slug)
	}
	rows := make([]UserRow, 0, len(users))
	for _, u := range users {
		orgs := byUser[u.ID]
		slices.Sort(orgs)
		rows = append(rows, UserRow{Username: u.Username, DisplayName: u.DisplayName, Owner: u.IsOwner == 1,
			Disabled: u.DisabledAt.Valid, Organizations: orgs})
	}
	return rows, nil
}

// CreateOrg creates an organization.
func (s *Service) CreateOrg(ctx context.Context, name, slug, timezone string) error {
	name, err := CheckName(name)
	if err != nil {
		return err
	}
	if err := CheckSlug(slug); err != nil {
		return err
	}
	if err := CheckTimezone(timezone); err != nil {
		return err
	}
	now := s.Now()
	id := ids.New()
	return s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if _, err := q.GetOrganizationBySlug(ctx, slug); err == nil {
			return &Error{Kind: ErrConflict, Msg: fmt.Sprintf("slug %s is taken", slug)}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := q.CreateOrganization(ctx, dbq.CreateOrganizationParams{ID: id, Name: name, Slug: slug, Timezone: timezone,
			CreatedAt: stamp(now), UpdatedAt: stamp(now)}); err != nil {
			return err
		}
		return audit.Record(ctx, q, now, s.operator(audit.OrganizationCreated, "organization", &id, &id,
			map[string]any{"name": name, "slug": slug, "timezone": timezone}))
	})
}

// OrgRow is one line of `org list`.
type OrgRow struct {
	Slug, Name, Timezone string
	Archived             bool
	Members              int64
}

// ListOrgs returns every organization sorted by slug.
func (s *Service) ListOrgs(ctx context.Context) ([]OrgRow, error) {
	orgs, err := s.DB.Queries().ListOrganizationsWithCounts(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]OrgRow, 0, len(orgs))
	for _, o := range orgs {
		rows = append(rows, OrgRow{Slug: o.Slug, Name: o.Name, Timezone: o.Timezone, Archived: o.ArchivedAt.Valid, Members: o.Members})
	}
	return rows, nil
}

// MemberRow is one line of `org members`.
type MemberRow struct {
	Username, DisplayName string
	Disabled              bool
}

// OrgMembers returns the active members of an organization sorted by username.
func (s *Service) OrgMembers(ctx context.Context, slug string) ([]MemberRow, error) {
	q := s.DB.Queries()
	o, err := lookupOrg(ctx, q, slug)
	if err != nil {
		return nil, err
	}
	members, err := q.ListMembersForCLI(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	rows := make([]MemberRow, 0, len(members))
	for _, m := range members {
		rows = append(rows, MemberRow{Username: m.Username, DisplayName: m.DisplayName, Disabled: m.DisabledAt.Valid})
	}
	return rows, nil
}

// SetArchived archives or restores an organization.
func (s *Service) SetArchived(ctx context.Context, slug string, archived bool) (Result, error) {
	now := s.Now()
	var res Result
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		o, err := lookupOrg(ctx, q, slug)
		if err != nil {
			return err
		}
		if o.ArchivedAt.Valid == archived {
			return nil
		}
		at, action := sql.NullString{}, audit.OrganizationRestored
		if archived {
			at, action = nullStr(stamp(now)), audit.OrganizationArchived
		}
		if err := q.SetOrganizationArchivedAt(ctx, dbq.SetOrganizationArchivedAtParams{ArchivedAt: at, UpdatedAt: stamp(now), ID: o.ID}); err != nil {
			return err
		}
		res.Changed = true
		return audit.Record(ctx, q, now, s.operator(action, "organization", &o.ID, &o.ID, nil))
	})
	return res, err
}

// AddMember adds a user to an organization or reactivates a removed membership.
func (s *Service) AddMember(ctx context.Context, slug, username string) (Result, error) {
	now := s.Now()
	var res Result
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		o, err := lookupOrg(ctx, q, slug)
		if err != nil {
			return err
		}
		u, _, err := lookupUser(ctx, q, username)
		if err != nil {
			return err
		}
		if o.ArchivedAt.Valid {
			return ruleErr("organization %s is archived; restore it first", slug)
		}
		m, err := q.GetMembership(ctx, dbq.GetMembershipParams{OrganizationID: o.ID, UserID: u.ID})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			err = q.InsertMembership(ctx, dbq.InsertMembershipParams{OrganizationID: o.ID, UserID: u.ID, CreatedAt: stamp(now)})
		case err != nil:
		case !m.RemovedAt.Valid:
			return nil
		default:
			err = q.SetMembershipRemovedAt(ctx, dbq.SetMembershipRemovedAtParams{OrganizationID: o.ID, UserID: u.ID})
		}
		if err != nil {
			return err
		}
		res.Changed = true
		return audit.Record(ctx, q, now, s.operator(audit.MembershipAdded, "membership", &u.ID, &o.ID, nil))
	})
	return res, err
}

// RemoveMember ends a user's membership and revokes their API tokens of the
// organization. Their sessions stay valid.
func (s *Service) RemoveMember(ctx context.Context, slug, username string) (Result, error) {
	now := s.Now()
	var res Result
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		o, err := lookupOrg(ctx, q, slug)
		if err != nil {
			return err
		}
		u, name, err := lookupUser(ctx, q, username)
		if err != nil {
			return err
		}
		m, err := q.GetMembership(ctx, dbq.GetMembershipParams{OrganizationID: o.ID, UserID: u.ID})
		if errors.Is(err, sql.ErrNoRows) || (err == nil && m.RemovedAt.Valid) {
			return ruleErr("user %s is not a member of %s", name, slug)
		}
		if err != nil {
			return err
		}
		if err := q.SetMembershipRemovedAt(ctx, dbq.SetMembershipRemovedAtParams{OrganizationID: o.ID, UserID: u.ID, RemovedAt: nullStr(stamp(now))}); err != nil {
			return err
		}
		revoked, err := tokens.RevokeMember(ctx, q, stamp(now), o.ID, u.ID)
		if err != nil {
			return err
		}
		res = Result{Changed: true, TokensRevoked: revoked}
		return audit.Record(ctx, q, now, s.operator(audit.MembershipRemoved, "membership", &u.ID, &o.ID,
			map[string]any{"tokens_revoked": revoked}))
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}
