// Package idempotency stores the response of a create request under a
// client-chosen key, so that a retry returns it instead of creating again.
package idempotency

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// Retention is how long a key is remembered.
const Retention = 30 * 24 * time.Hour

// ErrKeyReused means the key was stored for a request with another digest.
var ErrKeyReused = errors.New("idempotency: key used with a different request")

// Scope identifies one key. The same key in another scope is independent.
type Scope struct{ OrgID, Principal, Operation, Key string }

// Result is a stored response.
type Result struct {
	Status int
	Body   []byte
}

func cutoff(now time.Time) string { return now.UTC().Add(-Retention).Format(database.TimeLayout) }

// Lookup returns the stored response of an unexpired key, or nil when there is
// none. It must run in the same transaction as the Store that follows.
func Lookup(ctx context.Context, q *dbq.Queries, s Scope, digest string, now time.Time) (*Result, error) {
	row, err := q.GetIdempotencyKey(ctx, dbq.GetIdempotencyKeyParams{OrganizationID: s.OrgID, Principal: s.Principal,
		Operation: s.Operation, IdempotencyKey: s.Key, Cutoff: cutoff(now)})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("idempotency: lookup: %w", err)
	}
	if row.RequestDigest != digest {
		return nil, ErrKeyReused
	}
	return &Result{Status: int(row.ResponseStatus), Body: []byte(row.ResponseBody)}, nil
}

// Store deletes the organization's expired keys and records the response.
func Store(ctx context.Context, q *dbq.Queries, s Scope, digest string, status int, body []byte, now time.Time) error {
	if err := q.DeleteExpiredIdempotencyKeys(ctx, dbq.DeleteExpiredIdempotencyKeysParams{OrganizationID: s.OrgID, Cutoff: cutoff(now)}); err != nil {
		return fmt.Errorf("idempotency: prune: %w", err)
	}
	if err := q.InsertIdempotencyKey(ctx, dbq.InsertIdempotencyKeyParams{OrganizationID: s.OrgID, Principal: s.Principal, Operation: s.Operation,
		IdempotencyKey: s.Key, RequestDigest: digest, ResponseStatus: int64(status), ResponseBody: string(body),
		CreatedAt: now.UTC().Format(database.TimeLayout)}); err != nil {
		return fmt.Errorf("idempotency: store: %w", err)
	}
	return nil
}
