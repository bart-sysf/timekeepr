// Package tokens manages organization-bound API tokens: members create and
// revoke their own, and external clients authenticate with them. Only the
// SHA-256 digest of a secret is stored.
package tokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// Presets decide what a token may do.
const (
	PresetAgent   = "agent"
	PresetReports = "agent-reports"
)

const (
	prefix        = "tkr_"
	secretBytes   = 32
	hintLength    = len(prefix) + 4
	maxLabel      = 100
	maxActive     = 20
	touchInterval = 15 * time.Minute
	day           = 24 * time.Hour
	resource      = "api_token"
)

// ErrNotFound means the caller has no such unrevoked token in the organization.
var ErrNotFound = errors.New("tokens: not found")

var secretPattern = regexp.MustCompile(`^tkr_[A-Za-z0-9_-]{43}$`)

// Service creates, lists, revokes and authenticates tokens.
type Service struct {
	DB  *database.DB
	Now func() time.Time
	// Limits counts token requests and rejected tokens for every transport
	// that shares this service. A nil value gets a limiter on first use.
	Limits *auth.TokenLimiter

	limitsOnce sync.Once
}

func (s *Service) limits() *auth.TokenLimiter {
	s.limitsOnce.Do(func() {
		if s.Limits == nil {
			s.Limits = auth.NewTokenLimiter(time.Now)
		}
	})
	return s.Limits
}

// AllowRequest counts one request of a token; see auth.TokenLimiter.
func (s *Service) AllowRequest(tokenID string) (bool, time.Duration) {
	return s.limits().AllowRequest(tokenID)
}

// Acquire takes a place for one running request of a token; see
// auth.TokenLimiter.
func (s *Service) Acquire(tokenID string) (release func(), ok bool) {
	return s.limits().Acquire(tokenID)
}

// FailureBlocked reports whether ip has used up its failed token checks.
func (s *Service) FailureBlocked(ip string) (bool, time.Duration) {
	return s.limits().FailureBlocked(ip)
}

// RecordFailure counts one token that Authenticate rejected from ip.
func (s *Service) RecordFailure(ip string) { s.limits().RecordFailure(ip) }

// Token is a token as its owner sees it. It never holds the secret.
type Token struct {
	ID         string  `json:"id"`
	Label      string  `json:"label"`
	Preset     string  `json:"preset"`
	Hint       string  `json:"hint"`
	CreatedAt  string  `json:"created_at"`
	ExpiresAt  string  `json:"expires_at"`
	LastUsedAt *string `json:"last_used_at"`
	Expired    bool    `json:"expired"`
}

// Created is a new token with its secret, which is shown only this once.
type Created struct {
	Token  Token  `json:"token"`
	Secret string `json:"secret"`
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func stamp(t time.Time) string { return t.UTC().Format(database.TimeLayout) }

// expired reports whether a token no longer works at now. An unreadable time
// counts as expired.
func expired(expiresAt string, now time.Time) bool {
	t, err := time.Parse(database.TimeLayout, expiresAt)
	return err != nil || !now.Before(t)
}

func view(r dbq.ApiToken, now time.Time) Token {
	out := Token{ID: r.ID, Label: r.Label, Preset: r.Preset, Hint: r.TokenHint, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
		Expired: expired(r.ExpiresAt, now)}
	if r.LastUsedAt.Valid {
		out.LastUsedAt = &r.LastUsedAt.String
	}
	return out
}

// Digest is the stored form of a secret: the lowercase hex SHA-256 of the
// whole string.
func Digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func fieldErr(field, code string) error { return &catalog.FieldError{Field: field, Code: code} }

// check validates a create and returns the trimmed label. days is 0 when the
// request carried none.
func check(label, preset string, days int) (string, error) {
	label = strings.TrimSpace(label)
	switch {
	case label == "":
		return "", fieldErr("label", "required")
	case utf8.RuneCountInString(label) > maxLabel || strings.ContainsFunc(label, unicode.IsControl):
		return "", fieldErr("label", "invalid")
	case preset != PresetAgent && preset != PresetReports:
		return "", fieldErr("preset", "invalid")
	case days == 0:
		return "", fieldErr("expires_in_days", "required")
	case days != 30 && days != 90 && days != 365:
		return "", fieldErr("expires_in_days", "invalid")
	}
	return label, nil
}

// Create makes a token for an active member. Invalid input is a
// *catalog.FieldError. The caller checks the membership and that the
// organization is writable.
func (s *Service) Create(ctx context.Context, orgID, userID, label, preset string, days int) (Created, error) {
	label, err := check(label, preset, days)
	if err != nil {
		return Created{}, err
	}
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return Created{}, fmt.Errorf("tokens: secret: %w", err)
	}
	secret := prefix + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	row := dbq.ApiToken{ID: ids.New(), OrganizationID: orgID, UserID: userID, Label: label, Preset: preset,
		TokenDigest: Digest(secret), TokenHint: secret[:hintLength], CreatedAt: stamp(now),
		ExpiresAt: stamp(now.Add(time.Duration(days) * day))}
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		n, err := q.CountActiveAPITokens(ctx, dbq.CountActiveAPITokensParams{OrganizationID: orgID, UserID: userID, Now: stamp(now)})
		if err != nil {
			return err
		}
		if n >= maxActive {
			return fieldErr("label", "limit")
		}
		if err := q.InsertAPIToken(ctx, dbq.InsertAPITokenParams{ID: row.ID, OrganizationID: orgID, UserID: userID,
			Label: row.Label, Preset: row.Preset, TokenDigest: row.TokenDigest, TokenHint: row.TokenHint,
			CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt}); err != nil {
			return err
		}
		return record(ctx, q, now, orgID, userID, audit.APITokenCreated, row.ID,
			map[string]any{"label": label, "preset": preset, "expires_at": row.ExpiresAt})
	})
	if err != nil {
		return Created{}, err
	}
	return Created{Token: view(row, now), Secret: secret}, nil
}

func record(ctx context.Context, q *dbq.Queries, now time.Time, orgID, userID, action, id string, changes map[string]any) error {
	return audit.Record(ctx, q, now, audit.Event{OrganizationID: &orgID, ActorKind: audit.ActorUser, ActorUserID: &userID,
		Source: audit.SourceUI, Action: action, ResourceType: resource, ResourceID: &id, Changes: changes})
}

// List returns the user's unrevoked tokens of the organization, newest first,
// expired ones included.
func (s *Service) List(ctx context.Context, orgID, userID string) ([]Token, error) {
	rows, err := s.DB.Queries().ListAPITokens(ctx, dbq.ListAPITokensParams{OrganizationID: orgID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("tokens: list: %w", err)
	}
	now := s.now()
	out := make([]Token, 0, len(rows))
	for _, r := range rows {
		out = append(out, view(r, now))
	}
	return out, nil
}

// Revoke ends one of the user's tokens. The row stays, because audit events
// refer to it.
func (s *Service) Revoke(ctx context.Context, orgID, userID, id string) (Token, error) {
	now := s.now()
	var out Token
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		row, err := q.GetAPIToken(ctx, dbq.GetAPITokenParams{ID: id, OrganizationID: orgID, UserID: userID})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.RevokeAPIToken(ctx, dbq.RevokeAPITokenParams{RevokedAt: nullStr(stamp(now)), ID: id}); err != nil {
			return err
		}
		out = view(row, now)
		return record(ctx, q, now, orgID, userID, audit.APITokenRevoked, id, map[string]any{"reason": "user"})
	})
	if err != nil {
		return Token{}, err
	}
	return out, nil
}

// Authenticate resolves a secret to its principal, or auth.ErrUnauthenticated.
// It checks the live token, account and membership on every call.
func (s *Service) Authenticate(ctx context.Context, secret string) (auth.Principal, error) {
	if !secretPattern.MatchString(secret) {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	q := s.DB.Queries()
	row, err := q.GetAPITokenByDigest(ctx, Digest(secret))
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	if err != nil {
		return auth.Principal{}, fmt.Errorf("tokens: look up: %w", err)
	}
	now := s.now()
	if row.RevokedAt.Valid || row.DisabledAt.Valid || row.RemovedAt.Valid || expired(row.ExpiresAt, now) {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	last, err := time.Parse(database.TimeLayout, row.LastUsedAt.String)
	if !row.LastUsedAt.Valid || err != nil || now.Sub(last) >= touchInterval {
		// A failed write only leaves "last used" behind; it never denies a valid token.
		_ = q.TouchAPIToken(ctx, dbq.TouchAPITokenParams{LastUsedAt: nullStr(stamp(now)), ID: row.ID})
	}
	return auth.Principal{UserID: row.UserID, Username: row.Username, DisplayName: row.DisplayName, TokenID: row.ID,
		TokenOrgID: row.OrganizationID, Preset: row.Preset}, nil
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

// RevokeUser revokes all of a user's tokens. q belongs to the transaction of
// the change that causes it, and at is that change's time.
func RevokeUser(ctx context.Context, q *dbq.Queries, at, userID string) (int64, error) {
	return q.RevokeUserAPITokens(ctx, dbq.RevokeUserAPITokensParams{RevokedAt: nullStr(at), UserID: userID})
}

// RevokeMember revokes a user's tokens of one organization.
func RevokeMember(ctx context.Context, q *dbq.Queries, at, orgID, userID string) (int64, error) {
	return q.RevokeMemberAPITokens(ctx, dbq.RevokeMemberAPITokensParams{RevokedAt: nullStr(at), OrganizationID: orgID, UserID: userID})
}

// RevokeAll revokes every token, after a restore.
func RevokeAll(ctx context.Context, q *dbq.Queries, at string) (int64, error) {
	return q.RevokeAllAPITokens(ctx, nullStr(at))
}
