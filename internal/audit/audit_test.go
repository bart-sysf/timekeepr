package audit

import (
	"context"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

func TestRecordWritesTheRow(t *testing.T) {
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 6_000_000, time.FixedZone("x", 3600))
	id := "res-1"
	err = db.Tx(ctx, func(q *dbq.Queries) error {
		return Record(ctx, q, now, Event{ActorKind: ActorOperator, Source: SourceCLI, Action: UserDisabled,
			ResourceType: "user", ResourceID: &id, Changes: map[string]any{"sessions_revoked": 2}})
	})
	if err != nil {
		t.Fatal(err)
	}
	var occurred, action, changes string
	var org, actor *string
	row := db.SQL().QueryRow("SELECT occurred_at, organization_id, actor_user_id, action, changes FROM audit_events")
	if err := row.Scan(&occurred, &org, &actor, &action, &changes); err != nil {
		t.Fatal(err)
	}
	if occurred != "2026-01-02T02:04:05.006Z" || org != nil || actor != nil || action != UserDisabled || changes != `{"sessions_revoked":2}` {
		t.Fatalf("got %q %v %v %q %q", occurred, org, actor, action, changes)
	}
}

func TestRecordWithoutChangesStoresNull(t *testing.T) {
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	err = db.Tx(ctx, func(q *dbq.Queries) error {
		return Record(ctx, q, time.Now(), Event{ActorKind: ActorAnonymous, Source: SourceUI, Action: SessionLoginFailed, ResourceType: "user"})
	})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.SQL().QueryRow("SELECT count(*) FROM audit_events WHERE changes IS NULL AND resource_id IS NULL").Scan(&n); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}
