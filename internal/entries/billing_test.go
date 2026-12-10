package entries

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/idempotency"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// billingExample is the synthetic December 2026 of the billing rules. one,
// two and trip are outstanding, admin is not billable, gone is deleted and
// foreign belongs to the other organization.
type billingExample struct {
	*env
	cust                       catalog.Customer
	shop, backend              catalog.Project
	one, two, internal, gone   TimeEntry
	foreign                    TimeEntry
	trip                       MileageEntry
	oneItem, twoItem, tripItem SelectionItem
}

func newBillingExample(t *testing.T) *billingExample {
	t.Helper()
	e := &billingExample{env: newEnv(t)}
	var err error
	e.cust, err = e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "Acme Bakery"})
	e.must(err)
	e.shop, err = e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Webshop rebuild", CustomerID: &e.cust.ID})
	e.must(err)
	e.backend, err = e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Administration"})
	e.must(err)

	in := func(p catalog.Project, date string) string {
		return `"project_id":` + q(p.ID) + `,"work_date":` + q(date)
	}
	e.one = e.newTime(in(e.shop, "2026-12-02") + `,"duration_minutes":240`)
	e.trip = e.newMileage(in(e.shop, "2026-12-02") + `,"distance_meters":64000`)
	e.two = e.newTime(in(e.shop, "2026-12-04") + `,"duration_minutes":210,"user_id":` + q(e.bob) + `,"work_type_id":` + q(e.meet.ID))
	e.internal = e.newTime(in(e.backend, "2026-12-07") + `,"duration_minutes":150`)
	e.gone = e.newTime(in(e.shop, "2026-12-08") + `,"duration_minutes":60`)
	_, err = e.svc.DeleteTime(e.ctx, e.org.ID, e.gone.ID, e.actor, 1)
	e.must(err)

	cust, err := e.cat.CreateCustomer(e.ctx, e.other.ID, e.actor, catalog.CustomerInput{Name: "Sample Customer"})
	e.must(err)
	project, err := e.cat.CreateProject(e.ctx, e.other.ID, e.actor, catalog.ProjectInput{Name: "Sample project", CustomerID: &cust.ID})
	e.must(err)
	workType, err := e.cat.CreateWorkType(e.ctx, e.other.ID, e.actor, catalog.WorkTypeInput{Name: "Development"})
	e.must(err)
	e.foreign, _, err = e.svc.CreateTime(e.ctx, e.other, e.actor,
		e.timeBody(`"project_id":`+q(project.ID)+`,"work_type_id":`+q(workType.ID)+`,"work_date":"2026-12-02","duration_minutes":120`), nil)
	e.must(err)

	e.oneItem = SelectionItem{Kind: KindTime, ID: e.one.ID, Version: 1}
	e.twoItem = SelectionItem{Kind: KindTime, ID: e.two.ID, Version: 1}
	e.tripItem = SelectionItem{Kind: KindMileage, ID: e.trip.ID, Version: 1}
	return e
}

func (e *billingExample) process(items ...SelectionItem) (ProcessResult, error) {
	e.t.Helper()
	out, _, err := e.svc.Process(e.ctx, e.org.ID, e.actor, items, nil)
	return out, err
}

func (e *billingExample) audits() int {
	return e.count("SELECT count(*) FROM audit_events")
}

func wantStale(t *testing.T, err error, want ...Problem) {
	t.Helper()
	var stale *StaleError
	if !errors.As(err, &stale) {
		t.Errorf("got %v, want a stale selection", err)
		return
	}
	if !reflect.DeepEqual(stale.Problems, want) {
		t.Errorf("problems %+v, want %+v", stale.Problems, want)
	}
}

func problem(item SelectionItem, reason string) Problem {
	return Problem{Kind: item.Kind, ID: item.ID, Reason: reason}
}

func TestEntryStateBillable(t *testing.T) {
	e := newBillingExample(t)
	_, err := e.process(e.twoItem)
	e.must(err)
	page, err := e.svc.List(e.ctx, e.org.ID, Access{}, ListParams{Filter: Filter{State: StateBillable}, Ascending: true, Limit: 50})
	e.must(err)
	var got []string
	for _, item := range page.Items {
		switch v := item.(type) {
		case TimeEntry:
			got = append(got, v.ID)
		case MileageEntry:
			got = append(got, v.ID)
		}
	}
	if want := []string{e.one.ID, e.trip.ID, e.two.ID}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if page.Totals != (Totals{Count: 3, TimeMinutes: 450, MileageMeters: 64000}) {
		t.Fatalf("%+v", page.Totals)
	}
	var csv strings.Builder
	e.must(e.svc.WriteCSV(e.ctx, &csv, e.org.ID, Access{}, Filter{State: StateBillable}))
	if strings.Count(csv.String(), "\r\n") != 4 || strings.Contains(csv.String(), e.internal.ID) {
		t.Fatal(csv.String())
	}
}

func TestBillingWorkedExample(t *testing.T) {
	e := newBillingExample(t)
	read := func(f Filter) Billing {
		t.Helper()
		out, err := e.svc.Billing(e.ctx, e.org.ID, Access{}, f)
		e.must(err)
		return out
	}
	got := asJSON(t, read(Filter{State: StateUnprocessed}))
	want := `{"state":"unprocessed","mileage_excluded":false,` +
		`"totals":{"count":3,"time_count":2,"time_minutes":450,"mileage_count":1,"mileage_meters":64000},` +
		`"groups":[{"customer":{"id":` + q(e.cust.ID) + `,"name":"Acme Bakery","archived":false},"project":{"id":` + q(e.shop.ID) +
		`,"name":"Webshop rebuild","archived":false},"time_count":2,"time_minutes":450,"mileage_count":1,"mileage_meters":64000}]}`
	if got != want {
		t.Fatalf("%s\nwant %s", got, want)
	}
	dev := read(Filter{State: StateUnprocessed, WorkTypeID: e.dev.ID})
	if !dev.MileageExcluded || dev.Totals != (BillingTotals{Count: 1, TimeCount: 1, TimeMinutes: 240}) {
		t.Fatalf("%+v", dev)
	}
	if empty := asJSON(t, read(Filter{State: StateProcessed})); !strings.Contains(empty, `"groups":[]`) {
		t.Fatal(empty)
	}

	selection, err := e.svc.Selection(e.ctx, e.org.ID, Filter{State: StateUnprocessed})
	e.must(err)
	items := []SelectionItem{e.oneItem, e.tripItem, e.twoItem}
	if selection.Count != 3 || selection.Limit != 1000 || selection.TooLarge || !reflect.DeepEqual(selection.Items, items) {
		t.Fatalf("%+v", selection)
	}

	before := e.audits()
	idem := &Idempotency{Scope: idempotency.Scope{OrgID: e.org.ID, Principal: "user:" + e.alice, Operation: "billing.process", Key: "k1"},
		Digest: "d1", Status: 200, Render: func(v any) ([]byte, error) { return []byte(asJSON(t, v)), nil }}
	done, stored, err := e.svc.Process(e.ctx, e.org.ID, e.actor, items, idem)
	e.must(err)
	if done.Count != 3 || done.TimeMinutes != 450 || done.MileageMeters != 64000 || done.ProcessedAt == nil ||
		stored.Status != 200 || stored.Replayed || e.audits() != before+3 {
		t.Fatalf("%+v %+v", done, stored)
	}
	for i, item := range done.Items {
		if item != (SelectionItem{Kind: items[i].Kind, ID: items[i].ID, Version: 2}) {
			t.Fatalf("%+v", done.Items)
		}
	}
	one, err := e.svc.GetTime(e.ctx, e.org.ID, e.one.ID, Access{})
	e.must(err)
	if one.State != StateProcessed || *one.ProcessedAt != *done.ProcessedAt || one.UpdatedAt != *done.ProcessedAt || one.Version != 2 {
		t.Fatalf("%+v", one)
	}
	if n := e.count("SELECT count(*) FROM time_entries WHERE id = ? AND processed_by = ? AND updated_by = ? AND updated_source = 'ui'",
		e.one.ID, e.alice, e.alice); n != 1 {
		t.Fatal("processed_by or updated columns")
	}
	for _, tc := range [][2]string{{KindTime, e.one.ID}, {KindMileage, e.trip.ID}, {KindTime, e.two.ID}} {
		history, err := e.svc.History(e.ctx, e.org.ID, tc[0], tc[1], Access{})
		e.must(err)
		last := history[len(history)-1]
		if last.Action != "processed" || string(last.Changes) != `{"processed_at":`+q(*done.ProcessedAt)+`}` {
			t.Fatalf("%s %s", last.Action, last.Changes)
		}
	}

	_, replay, err := e.svc.Process(e.ctx, e.org.ID, e.actor, items, idem)
	e.must(err)
	if !replay.Replayed || replay.Status != 200 || string(replay.Body) != string(stored.Body) || e.audits() != before+3 {
		t.Fatalf("%+v", replay)
	}
	reused := *idem
	reused.Digest = "d2"
	if _, _, err := e.svc.Process(e.ctx, e.org.ID, e.actor, items, &reused); !errors.Is(err, idempotency.ErrKeyReused) {
		t.Fatalf("%v", err)
	}

	one2 := SelectionItem{Kind: KindTime, ID: e.one.ID, Version: 2}
	internal := SelectionItem{Kind: KindTime, ID: e.internal.ID, Version: 1}
	foreign := SelectionItem{Kind: KindTime, ID: e.foreign.ID, Version: 1}
	_, err = e.process(one2, internal)
	wantStale(t, err, problem(one2, "already_processed"), problem(internal, "not_billable"))
	_, err = e.process(one2, foreign)
	wantStale(t, err, problem(one2, "already_processed"), problem(foreign, "not_found"))
	if _, err := e.patchTime(e.one.ID, 2, `{"description":"Checkout flow"}`); !errors.Is(err, ErrProcessed) {
		t.Fatalf("%v", err)
	}

	back, _, err := e.svc.Reopen(e.ctx, e.org.ID, e.actor, []SelectionItem{one2}, nil)
	e.must(err)
	if back.Count != 1 || back.TimeMinutes != 240 || back.ProcessedAt != nil || strings.Contains(asJSON(t, back), "processed_at") ||
		!reflect.DeepEqual(back.Items, []SelectionItem{{Kind: KindTime, ID: e.one.ID, Version: 3}}) {
		t.Fatalf("%+v", back)
	}
	history, err := e.svc.History(e.ctx, e.org.ID, KindTime, e.one.ID, Access{})
	e.must(err)
	last := history[len(history)-1]
	if last.Action != "reopened" || string(last.Changes) != `{"processed_at":`+q(*done.ProcessedAt)+`,"processed_by":`+q(e.alice)+`}` {
		t.Fatalf("%s %s", last.Action, last.Changes)
	}
	_, err = e.patchTime(e.one.ID, 3, `{"description":"Checkout flow"}`)
	e.must(err)
	processed := read(Filter{State: StateProcessed})
	if processed.Totals != (BillingTotals{Count: 2, TimeCount: 1, TimeMinutes: 210, MileageCount: 1, MileageMeters: 64000}) {
		t.Fatalf("%+v", processed.Totals)
	}

	own := Access{OwnerID: e.alice}
	mine, err := e.svc.Billing(e.ctx, e.org.ID, own, Filter{State: StateBillable})
	e.must(err)
	if mine.Totals != (BillingTotals{Count: 2, TimeCount: 1, TimeMinutes: 240, MileageCount: 1, MileageMeters: 64000}) {
		t.Fatalf("%+v", mine.Totals)
	}
	if _, err := e.svc.Billing(e.ctx, e.org.ID, own, Filter{State: StateBillable, UserID: e.bob}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("%v", err)
	}
	token := e.tokenActor(true)
	if _, _, err := e.svc.Process(e.ctx, e.org.ID, token, []SelectionItem{{Kind: KindTime, ID: e.one.ID, Version: 4}}, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("%v", err)
	}
	if _, _, err := e.svc.Reopen(e.ctx, e.org.ID, token, []SelectionItem{{Kind: KindTime, ID: e.two.ID, Version: 2}}, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("%v", err)
	}
}

func TestBillingGroupOrder(t *testing.T) {
	e := newBillingExample(t)
	early, err := e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "aardvark Example"})
	e.must(err)
	project, err := e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Zebra", CustomerID: &early.ID})
	e.must(err)
	e.newTime(`"project_id":` + q(project.ID))
	out, err := e.svc.Billing(e.ctx, e.org.ID, Access{}, Filter{})
	e.must(err)
	var names []string
	for _, g := range out.Groups {
		names = append(names, g.Project.Name)
	}
	if want := []string{"Zebra", "Webshop rebuild", "Administration"}; !reflect.DeepEqual(names, want) || out.Groups[2].Customer != nil {
		t.Fatalf("%v", names)
	}
	if !strings.Contains(asJSON(t, out), `"customer":null`) {
		t.Fatal("an internal project has a null customer")
	}

	// Customers with one name are ordered by ID, before the project names.
	var twins []string
	for _, name := range []string{"Zulu", "Alpha"} {
		cust, err := e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "Twin " + name})
		e.must(err)
		p, err := e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: name, CustomerID: &cust.ID})
		e.must(err)
		e.exec("UPDATE customers SET name = 'Twin' WHERE id = ?", cust.ID)
		e.newTime(`"project_id":` + q(p.ID))
		twins = append(twins, name)
	}
	out, err = e.svc.Billing(e.ctx, e.org.ID, Access{}, Filter{})
	e.must(err)
	if got := []string{out.Groups[2].Project.Name, out.Groups[3].Project.Name}; !reflect.DeepEqual(got, twins) {
		t.Fatalf("%v, want %v", got, twins)
	}
}

func TestBillingStale(t *testing.T) {
	e := newBillingExample(t)
	_, err := e.process(e.twoItem)
	e.must(err)
	item := func(kind, id string, version int64) SelectionItem {
		return SelectionItem{Kind: kind, ID: id, Version: version}
	}
	unknown := item(KindTime, ids.New(), 1)
	otherKind := item(KindMileage, e.one.ID, 1)
	foreign := item(KindTime, e.foreign.ID, 1)
	deleted := item(KindTime, e.gone.ID, 1) // stale version too: deleted wins
	staleProcessed := item(KindTime, e.two.ID, 1)
	staleInternal := item(KindTime, e.internal.ID, 9)
	internal := item(KindTime, e.internal.ID, 1)
	processed := item(KindTime, e.two.ID, 2)

	before := e.audits()
	_, err = e.process(unknown, e.oneItem, otherKind, foreign, deleted, staleProcessed)
	wantStale(t, err, problem(unknown, "not_found"), problem(otherKind, "not_found"), problem(foreign, "not_found"),
		problem(deleted, "deleted"), problem(staleProcessed, "version_conflict"))
	_, err = e.process(staleInternal)
	wantStale(t, err, problem(staleInternal, "version_conflict"))
	_, err = e.process(internal, processed, e.tripItem)
	wantStale(t, err, problem(internal, "not_billable"), problem(processed, "already_processed"))
	_, _, err = e.svc.Reopen(e.ctx, e.org.ID, e.actor, []SelectionItem{processed, e.oneItem, internal, deleted}, nil)
	wantStale(t, err, problem(e.oneItem, "not_processed"), problem(internal, "not_processed"), problem(deleted, "deleted"))
	if e.audits() != before {
		t.Fatal("a stale selection was audited")
	}
	if n := e.count("SELECT count(*) FROM time_entries WHERE processed_at IS NOT NULL"); n != 1 {
		t.Fatalf("%d processed", n)
	}
	if n := e.count("SELECT count(*) FROM mileage_entries WHERE processed_at IS NOT NULL OR version != 1"); n != 0 {
		t.Fatal("partial application")
	}

	// A failed request stores nothing, so the key runs again.
	idem := &Idempotency{Scope: idempotency.Scope{OrgID: e.org.ID, Principal: "user:" + e.alice, Operation: "billing.process", Key: "k2"},
		Digest: "d", Status: 200, Render: func(v any) ([]byte, error) { return []byte(asJSON(t, v)), nil }}
	for range 2 {
		_, _, err = e.svc.Process(e.ctx, e.org.ID, e.actor, []SelectionItem{internal}, idem)
		wantStale(t, err, problem(internal, "not_billable"))
	}
}

func TestBillingServiceValidation(t *testing.T) {
	e := newBillingExample(t)
	many := make([]SelectionItem, MaxBatch+1)
	for i := range many {
		many[i] = SelectionItem{Kind: KindTime, ID: ids.New(), Version: 1}
	}
	_, err := e.process()
	wantField(t, err, "items", "required")
	_, err = e.process(many...)
	wantField(t, err, "items", "too_many")
	_, err = e.process(e.oneItem, SelectionItem{Kind: KindTime, ID: e.one.ID, Version: 2})
	wantField(t, err, "items", "duplicate")
	_, _, err = e.svc.Reopen(e.ctx, e.org.ID, e.actor, nil, nil)
	wantField(t, err, "items", "required")
}

// manyTrips inserts n billable mileage entries of alice, without audit events.
func (e *billingExample) manyTrips(n int) {
	e.t.Helper()
	for i := range n {
		e.exec(`INSERT INTO mileage_entries (id, organization_id, user_id, project_id, work_date, distance_meters, origin, destination,
		            return_trip, purpose, search_key, is_billable, created_at, created_by, created_source, updated_at, updated_by, updated_source)
		        VALUES (?, ?, ?, ?, '2026-11-01', 1000, 'Office', 'Station', 0, ?, '', 1, ?, ?, 'ui', ?, ?, 'ui')`,
			ids.New(), e.org.ID, e.alice, e.shop.ID, fmt.Sprint("Visit ", i), stampNow, e.alice, stampNow, e.alice)
	}
}

func TestBillingSelectionTooLarge(t *testing.T) {
	e := newBillingExample(t)
	e.manyTrips(998)
	got, err := e.svc.Selection(e.ctx, e.org.ID, Filter{State: StateUnprocessed})
	e.must(err)
	if got.Count != 1001 || !got.TooLarge || got.Limit != 1000 || !strings.Contains(asJSON(t, got), `"items":[]`) {
		t.Fatalf("%d %t %d items", got.Count, got.TooLarge, len(got.Items))
	}
	e.exec("UPDATE time_entries SET deleted_at = ?, deleted_by = ? WHERE id = ?", stampNow, e.alice, e.one.ID)
	got, err = e.svc.Selection(e.ctx, e.org.ID, Filter{State: StateUnprocessed})
	e.must(err)
	if got.Count != 1000 || got.TooLarge || len(got.Items) != 1000 {
		t.Fatalf("%d %t %d items", got.Count, got.TooLarge, len(got.Items))
	}
}

func TestBillingBatch1000(t *testing.T) {
	e := newBillingExample(t)
	e.manyTrips(1000)
	got, err := e.svc.Selection(e.ctx, e.org.ID, Filter{DateTo: "2026-11-30", State: StateUnprocessed})
	e.must(err)
	out, err := e.process(got.Items...)
	e.must(err)
	if out.Count != 1000 || out.MileageMeters != 1_000_000 {
		t.Fatalf("%d %d", out.Count, out.MileageMeters)
	}
}
