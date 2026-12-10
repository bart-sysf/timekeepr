// Package organization lists organizations for a member and guards every
// organization-scoped request with a live membership check.
package organization

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/apierror"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// ErrNotFound means the organization does not exist or the user is not an
// active member. Callers cannot tell the cases apart on purpose.
var ErrNotFound = errors.New("organization: not found")

// Org is an organization as the API shows it.
type Org struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Timezone string `json:"timezone"`
	Archived bool   `json:"archived"`
	Version  int64  `json:"version"`
}

// Member is a member of an organization, active or removed.
type Member struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Disabled    bool   `json:"disabled"`
	Removed     bool   `json:"removed"`
}

// Service reads organizations for the web API.
type Service struct{ DB *database.DB }

// ListForUser returns the user's active memberships' organizations, archived
// ones included, sorted by name then slug.
func (s *Service) ListForUser(ctx context.Context, userID string) ([]Org, error) {
	rows, err := s.DB.Queries().ListOrganizationsForUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("organization: list: %w", err)
	}
	out := make([]Org, 0, len(rows))
	for _, r := range rows {
		out = append(out, Org{ID: r.ID, Name: r.Name, Slug: r.Slug, Timezone: r.Timezone, Archived: r.ArchivedAt.Valid, Version: r.Version})
	}
	return out, nil
}

// GetForMember loads the organization joined to the user's active membership.
func (s *Service) GetForMember(ctx context.Context, orgID, userID string) (Org, error) {
	r, err := s.DB.Queries().GetOrganizationForMember(ctx, dbq.GetOrganizationForMemberParams{OrganizationID: orgID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return Org{}, ErrNotFound
	}
	if err != nil {
		return Org{}, fmt.Errorf("organization: get: %w", err)
	}
	return Org{ID: r.ID, Name: r.Name, Slug: r.Slug, Timezone: r.Timezone, Archived: r.ArchivedAt.Valid, Version: r.Version}, nil
}

// Members returns the members sorted by display name, then username: the
// active ones, and with includeRemoved the former ones too.
func (s *Service) Members(ctx context.Context, orgID string, includeRemoved bool) ([]Member, error) {
	out := []Member{}
	if includeRemoved {
		rows, err := s.DB.Queries().ListMembersWithRemovedForAPI(ctx, orgID)
		if err != nil {
			return nil, fmt.Errorf("organization: members: %w", err)
		}
		for _, r := range rows {
			out = append(out, Member{ID: r.ID, Username: r.Username, DisplayName: r.DisplayName, Disabled: r.DisabledAt.Valid, Removed: r.RemovedAt.Valid})
		}
		return out, nil
	}
	rows, err := s.DB.Queries().ListMembersForAPI(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("organization: members: %w", err)
	}
	for _, r := range rows {
		out = append(out, Member{ID: r.ID, Username: r.Username, DisplayName: r.DisplayName, Disabled: r.DisabledAt.Valid})
	}
	return out, nil
}

type orgKey struct{}

// Middleware resolves {orgId} for the authenticated principal on every
// request. A malformed ID, a missing organization and a missing or removed
// membership all answer 404. It must run after the session middleware.
func Middleware(svc *Service, onError func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			id := chi.URLParam(r, "orgId")
			// A token works in its own organization only.
			if !ok || !ids.Valid(id) || (p.IsToken() && p.TokenOrgID != id) {
				apierror.Write(w, http.StatusNotFound, "not_found", "Not found.", nil)
				return
			}
			org, err := svc.GetForMember(r.Context(), id, p.UserID)
			switch {
			case errors.Is(err, ErrNotFound):
				apierror.Write(w, http.StatusNotFound, "not_found", "Not found.", nil)
			case err != nil:
				onError(w, r, err)
			default:
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), orgKey{}, org)))
			}
		})
	}
}

// FromContext returns the organization the middleware stored.
func FromContext(ctx context.Context) Org {
	org, _ := ctx.Value(orgKey{}).(Org)
	return org
}

// WithOrg returns ctx carrying org, for tests of handlers behind the middleware.
func WithOrg(ctx context.Context, org Org) context.Context {
	return context.WithValue(ctx, orgKey{}, org)
}

// RequireWritable answers 409 organization_archived and returns false when the
// organization is archived. Write routes call it before changing anything.
func RequireWritable(w http.ResponseWriter, org Org) bool {
	if org.Archived {
		apierror.Write(w, http.StatusConflict, "organization_archived", "This organization is archived.", nil)
		return false
	}
	return true
}
