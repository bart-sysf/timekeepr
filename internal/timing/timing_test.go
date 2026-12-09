package timing

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"
)

func amsterdam(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestMinutes(t *testing.T) {
	loc := amsterdam(t)
	for _, tc := range []struct {
		date, start, end string
		next             bool
		want             int
		err              error
	}{
		{"2027-01-15", "09:00", "11:30", false, 150, nil},
		{"2027-01-15", "22:00", "06:00", true, 480, nil},
		{"2027-01-15", "00:00", "00:00", true, 1440, nil},
		{"2027-01-15", "11:30", "09:00", false, 0, ErrEndNotAfterStart},
		{"2027-01-15", "09:00", "09:00", false, 0, ErrEndNotAfterStart},
		{"2027-03-28", "02:30", "04:00", false, 0, ErrStartNonexistent},
		{"2027-03-28", "01:00", "02:15", false, 0, ErrEndNonexistent},
		{"2027-03-28", "01:30", "03:30", false, 60, nil},
		{"2027-03-27", "22:00", "06:00", true, 420, nil},
		{"2027-10-31", "01:30", "03:30", false, 180, nil},
		{"2027-10-31", "02:30", "03:00", false, 90, nil},
		{"2027-10-31", "02:00", "02:59", false, 59, nil},
		{"2027-10-30", "22:00", "06:00", true, 540, nil},
		{"2027-10-31", "00:00", "00:00", true, 0, ErrRange},
		{"2027-01-15", "08:00", "09:00", true, 0, ErrRange},
	} {
		date, ok := ParseDate(tc.date)
		if !ok {
			t.Fatal(tc.date)
		}
		got, err := Minutes(date, tc.start, tc.end, tc.next, loc)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s %s-%s next=%v: got %d, %v; want %d, %v", tc.date, tc.start, tc.end, tc.next, got, err, tc.want, tc.err)
		}
	}
}

func TestResolveFirstOccurrence(t *testing.T) {
	got, ok := Resolve(Civil{2027, time.October, 31}, 2, 30, amsterdam(t))
	if !ok || got.UTC().Format(time.RFC3339) != "2027-10-31T00:30:00Z" {
		t.Fatalf("%v %v", got, ok)
	}
}

func TestParseClock(t *testing.T) {
	for s, want := range map[string]bool{
		"00:00": true, "23:59": true, "09:05": true,
		"24:00": false, "12:60": false, "9:00": false, "09:0": false, "0900": false, "": false, "+1:00": false, "-1:00": false, "09:00:00": false, " 9:00": false,
	} {
		if _, _, ok := ParseClock(s); ok != want {
			t.Errorf("%q: %v", s, ok)
		}
	}
}

func TestParseDate(t *testing.T) {
	for s, want := range map[string]bool{
		"2000-01-01": true, "2099-12-31": true, "2028-02-29": true,
		"1999-12-31": false, "2100-01-01": false, "2027-02-29": false, "2027-13-01": false, "2027-1-5": false, "": false, "2027-01-15T00:00": false,
	} {
		d, ok := ParseDate(s)
		if ok != want || (ok && d.String() != s) {
			t.Errorf("%q: %v %v", s, d, ok)
		}
	}
}
