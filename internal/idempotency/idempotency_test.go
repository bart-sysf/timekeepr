package idempotency

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

const (
	orgA = "org-a"
	orgB = "org-b"
)

func TestStoreLookupAndPrune(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, id := range []string{orgA, orgB} {
		if _, err := db.SQL().Exec("INSERT INTO organizations (id, name, slug, timezone, created_at, updated_at) VALUES (?, ?, ?, 'UTC', 'x', 'x')", id, id, id); err != nil {
			t.Fatal(err)
		}
	}
	tx := func(fn func(q *dbq.Queries) error) {
		t.Helper()
		if err := db.Tx(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	scope := Scope{OrgID: orgA, Principal: "user:1", Operation: "time_entries.create", Key: "k1"}
	look := func(s Scope, digest string, at time.Time) (res *Result, err error) {
		tx(func(q *dbq.Queries) error {
			res, err = Lookup(ctx, q, s, digest, at)
			return nil
		})
		return res, err
	}

	if res, err := look(scope, "d1", now); res != nil || err != nil {
		t.Fatalf("unknown key: %v %v", res, err)
	}
	tx(func(q *dbq.Queries) error { return Store(ctx, q, scope, "d1", 201, []byte("{\"a\":1}\n"), now) })
	res, err := look(scope, "d1", now.Add(time.Hour))
	if err != nil || res == nil || res.Status != 201 || string(res.Body) != "{\"a\":1}\n" {
		t.Fatalf("replay: %+v %v", res, err)
	}
	if _, err := look(scope, "d2", now); !errors.Is(err, ErrKeyReused) {
		t.Fatalf("mismatch: %v", err)
	}
	// Every part of the scope separates keys.
	for _, other := range []Scope{
		{orgB, scope.Principal, scope.Operation, scope.Key},
		{orgA, "user:2", scope.Operation, scope.Key},
		{orgA, scope.Principal, "mileage_entries.create", scope.Key},
		{orgA, scope.Principal, scope.Operation, "k2"},
	} {
		if res, err := look(other, "d2", now); res != nil || err != nil {
			t.Fatalf("%+v: %v %v", other, res, err)
		}
	}
	// Exactly 30 days old still replays; older behaves as new.
	if res, err := look(scope, "d1", now.Add(Retention)); res == nil || err != nil {
		t.Fatalf("at the limit: %v %v", res, err)
	}
	later := now.Add(Retention + time.Millisecond)
	if res, err := look(scope, "d2", later); res != nil || err != nil {
		t.Fatalf("expired: %v %v", res, err)
	}
	// Storing prunes expired keys of the same organization only, so the
	// expired key can be stored again.
	other := Scope{orgB, "user:1", "time_entries.create", "kb"}
	tx(func(q *dbq.Queries) error { return Store(ctx, q, other, "d1", 201, []byte("b"), now) })
	tx(func(q *dbq.Queries) error { return Store(ctx, q, scope, "d2", 201, []byte("new"), later) })
	var a, b int
	if err := db.SQL().QueryRow("SELECT (SELECT COUNT(*) FROM idempotency_keys WHERE organization_id = ?), (SELECT COUNT(*) FROM idempotency_keys WHERE organization_id = ?)", orgA, orgB).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	if a != 1 || b != 1 {
		t.Fatalf("rows: %d %d", a, b)
	}
}
