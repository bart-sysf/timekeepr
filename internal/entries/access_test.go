package entries

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/idempotency"
)

// tokenActor is the owner writing through an API token. The token row exists
// so that audit events can refer to it.
func (e *env) tokenActor(readAll bool) catalog.Actor {
	e.t.Helper()
	e.exec(`INSERT OR IGNORE INTO api_tokens (id, organization_id, user_id, label, preset, token_digest, token_hint, created_at, expires_at)
		VALUES ('tok', ?, ?, 'Agent', 'agent', 'digest', 'tkr_abcd', ?, ?)`, e.org.ID, e.alice, stampNow, stampNow)
	return catalog.Actor{UserID: e.alice, Source: "api", TokenID: "tok", ReadAll: readAll}
}

func TestAccessLimitsReadsToTheOwner(t *testing.T) {
	e := newEnv(t)
	mine, theirs := e.newTime(""), e.newTime(`"user_id":"`+e.bob+`"`)
	myTrip, theirTrip := e.newMileage(""), e.newMileage(`"user_id":"`+e.bob+`"`)
	own := Access{OwnerID: e.alice}

	for name, read := range map[string]func(string, string, Access) error{
		"time":         func(org, id string, a Access) error { _, err := e.svc.GetTime(e.ctx, org, id, a); return err },
		"mileage":      func(org, id string, a Access) error { _, err := e.svc.GetMileage(e.ctx, org, id, a); return err },
		"time history": func(org, id string, a Access) error { _, err := e.svc.History(e.ctx, org, KindTime, id, a); return err },
		"mileage history": func(org, id string, a Access) error {
			_, err := e.svc.History(e.ctx, org, KindMileage, id, a)
			return err
		},
	} {
		ids := [2]string{mine.ID, theirs.ID}
		if strings.HasPrefix(name, "mileage") {
			ids = [2]string{myTrip.ID, theirTrip.ID}
		}
		e.must(read(e.org.ID, ids[0], own))
		e.must(read(e.org.ID, ids[1], Access{}))
		if err := read(e.org.ID, ids[1], own); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s of another user: %v", name, err)
		}
	}

	page, err := e.svc.List(e.ctx, e.org.ID, own, ListParams{Limit: 50})
	e.must(err)
	if page.Totals.Count != 2 || len(page.Items) != 2 {
		t.Errorf("own list %+v", page.Totals)
	}
	page, err = e.svc.List(e.ctx, e.org.ID, own, ListParams{Filter: Filter{UserID: e.alice}, Limit: 50})
	e.must(err)
	if page.Totals.Count != 2 {
		t.Errorf("own list by own ID %+v", page.Totals)
	}
	all, err := e.svc.List(e.ctx, e.org.ID, Access{}, ListParams{Limit: 50})
	e.must(err)
	if all.Totals.Count != 4 {
		t.Errorf("full list %+v", all.Totals)
	}
	var csv bytes.Buffer
	e.must(e.svc.WriteCSV(e.ctx, &csv, e.org.ID, own, Filter{}))
	if strings.Contains(csv.String(), theirs.ID) || !strings.Contains(csv.String(), mine.ID) {
		t.Error("export", csv.String())
	}
	week, err := e.svc.Week(e.ctx, e.org, own, "", "2027-01-11")
	e.must(err)
	if week.User.ID != e.alice || week.Totals.TimeMinutes != 60 {
		t.Errorf("week %+v", week.Totals)
	}

	other := Filter{UserID: e.bob}
	_, listErr := e.svc.List(e.ctx, e.org.ID, own, ListParams{Filter: other, Limit: 50})
	csv.Reset()
	csvErr := e.svc.WriteCSV(e.ctx, &csv, e.org.ID, own, other)
	_, weekErr := e.svc.Week(e.ctx, e.org, own, e.bob, "2027-01-11")
	for name, err := range map[string]error{"list": listErr, "export": csvErr, "week": weekErr} {
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("%s of another user: %v", name, err)
		}
	}
	if csv.Len() != 0 {
		t.Error("a refused export wrote", csv.String())
	}
}

func TestTokenWritesAreOwn(t *testing.T) {
	e := newEnv(t)
	theirs, theirTrip := e.newTime(`"user_id":"`+e.bob+`"`), e.newMileage(`"user_id":"`+e.bob+`"`)
	bob := `"user_id":"` + e.bob + `"`
	before := e.count("SELECT count(*) FROM audit_events")

	for _, readAll := range []bool{false, true} {
		a := e.tokenActor(readAll)
		_, _, timeErr := e.svc.CreateTime(e.ctx, e.org, a, e.timeBody(bob), nil)
		_, _, tripErr := e.svc.CreateMileage(e.ctx, e.org.ID, a, e.mileageBody(bob), nil)
		own, foreign, ownTrip, foreignTrip := e.timeBody(""), e.timeBody(bob), e.mileageBody(""), e.mileageBody(bob)
		_, _, firstErr := e.svc.Register(e.ctx, e.org, a, &foreign, &ownTrip, nil)
		_, _, secondErr := e.svc.Register(e.ctx, e.org, a, &own, &foreignTrip, nil)
		for name, err := range map[string]error{"time": timeErr, "mileage": tripErr, "registration time": firstErr, "registration mileage": secondErr} {
			if !errors.Is(err, ErrForbidden) {
				t.Errorf("readAll=%t create %s for another user: %v", readAll, name, err)
			}
		}

		want := ErrNotFound
		if readAll {
			want = ErrForbidden
		}
		// Neither the version nor the processed state of another user's entry shows.
		e.exec("UPDATE time_entries SET processed_at = ?, processed_by = ? WHERE id = ?", stampNow, e.alice, theirs.ID)
		for _, version := range []int64{1, 99} {
			if _, err := e.svc.UpdateTime(e.ctx, e.org, theirs.ID, a, version, fields[TimeFields](t, `{"description":"x"}`)); !errors.Is(err, want) {
				t.Errorf("readAll=%t patch another user's time: %v", readAll, err)
			}
			if _, err := e.svc.UpdateMileage(e.ctx, e.org.ID, theirTrip.ID, a, version, fields[MileageFields](t, `{"purpose":"x"}`)); !errors.Is(err, want) {
				t.Errorf("readAll=%t patch another user's mileage: %v", readAll, err)
			}
		}
		e.exec("UPDATE time_entries SET processed_at = NULL, processed_by = NULL WHERE id = ?", theirs.ID)

		// A token never deletes or restores, whatever route calls the service.
		_, delTime := e.svc.DeleteTime(e.ctx, e.org.ID, theirs.ID, a, theirs.Version)
		_, restoreTime := e.svc.RestoreTime(e.ctx, e.org.ID, theirs.ID, a, theirs.Version)
		_, delTrip := e.svc.DeleteMileage(e.ctx, e.org.ID, theirTrip.ID, a, theirTrip.Version)
		_, restoreTrip := e.svc.RestoreMileage(e.ctx, e.org.ID, theirTrip.ID, a, theirTrip.Version)
		for _, err := range []error{delTime, restoreTime, delTrip, restoreTrip} {
			if !errors.Is(err, ErrForbidden) {
				t.Errorf("readAll=%t delete or restore: %v", readAll, err)
			}
		}
	}
	if n := e.count("SELECT count(*) FROM audit_events"); n != before {
		t.Fatalf("refused writes recorded %d events", n-before)
	}

	a := e.tokenActor(false)
	made, _, err := e.svc.CreateTime(e.ctx, e.org, a, e.timeBody(""), nil)
	e.must(err)
	if made.User.ID != e.alice || made.Source != "api" {
		t.Fatalf("%+v", made)
	}
	_, _, err = e.svc.CreateMileage(e.ctx, e.org.ID, a, e.mileageBody(`"user_id":"`+e.alice+`"`), nil)
	e.must(err)
	if _, err := e.svc.UpdateTime(e.ctx, e.org, made.ID, a, made.Version, fields[TimeFields](t, `{`+bob+`}`)); !errors.Is(err, ErrForbidden) {
		t.Errorf("handing an entry to another user: %v", err)
	}
	_, err = e.svc.UpdateTime(e.ctx, e.org, made.ID, a, made.Version, fields[TimeFields](t, `{"description":"Corrected","user_id":"`+e.alice+`"}`))
	e.must(err)
	if n := e.count("SELECT count(*) FROM time_entries WHERE id = ? AND created_source = 'api' AND updated_source = 'api'", made.ID); n != 1 {
		t.Error("entry source")
	}
	if n := e.count("SELECT count(*) FROM audit_events WHERE resource_id = ? AND source = 'api' AND token_id = 'tok'", made.ID); n != 2 {
		t.Error("audit token", n)
	}
	if n := e.count("SELECT count(*) FROM audit_events WHERE source = 'ui' AND token_id IS NOT NULL"); n != 0 {
		t.Error("a session event with a token", n)
	}
}

func TestTokenReplayDoesNotSkipTheUserCheck(t *testing.T) {
	e := newEnv(t)
	idem := &Idempotency{Scope: idempotency.Scope{OrgID: e.org.ID, Principal: "token:tok", Operation: "time_entries.create", Key: "k"},
		Digest: "d", Render: func(any) ([]byte, error) { return []byte("{}"), nil }}
	a := e.tokenActor(true)
	_, _, err := e.svc.CreateTime(e.ctx, e.org, a, e.timeBody(""), idem)
	e.must(err)
	if _, stored, err := e.svc.CreateTime(e.ctx, e.org, a, e.timeBody(`"user_id":"`+e.bob+`"`), idem); !errors.Is(err, ErrForbidden) || stored != nil {
		t.Errorf("replay: %v %v", stored, err)
	}
}
