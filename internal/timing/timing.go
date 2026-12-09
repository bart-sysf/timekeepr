// Package timing turns a start and end wall-clock time in an IANA zone into a
// duration, handling skipped and repeated times around offset changes.
package timing

import (
	"errors"
	"time"
)

// Errors of Minutes.
var (
	ErrStartNonexistent = errors.New("timing: start does not exist")
	ErrEndNonexistent   = errors.New("timing: end does not exist")
	ErrEndNotAfterStart = errors.New("timing: end not after start")
	ErrRange            = errors.New("timing: duration out of range")
)

// Civil is a calendar date without a time or zone.
type Civil struct {
	Year  int
	Month time.Month
	Day   int
}

const dateLayout = "2006-01-02"

// String returns YYYY-MM-DD.
func (c Civil) String() string {
	return time.Date(c.Year, c.Month, c.Day, 0, 0, 0, 0, time.UTC).Format(dateLayout)
}

func (c Civil) next() Civil {
	t := time.Date(c.Year, c.Month, c.Day+1, 0, 0, 0, 0, time.UTC)
	return Civil{t.Year(), t.Month(), t.Day()}
}

// ParseDate parses YYYY-MM-DD from 2000-01-01 to 2099-12-31. Parsing rejects
// impossible dates such as 2027-02-29.
func ParseDate(s string) (Civil, bool) {
	t, err := time.Parse(dateLayout, s)
	if err != nil || t.Year() < 2000 || t.Year() > 2099 || t.Format(dateLayout) != s {
		return Civil{}, false
	}
	return Civil{t.Year(), t.Month(), t.Day()}, true
}

// ParseClock parses "HH:MM" (two digits each, 00:00–23:59).
func ParseClock(s string) (hour, minute int, ok bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, 0, false
	}
	for _, i := range []int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return 0, 0, false
		}
	}
	hour = int(s[0]-'0')*10 + int(s[1]-'0')
	minute = int(s[3]-'0')*10 + int(s[4]-'0')
	if hour > 23 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

// Resolve returns the first instant at which loc's wall clock shows date at
// hour:minute, or ok=false when that wall time is skipped. time.Date does not
// say which instant it picks around an offset change, so every offset in use
// within a day of the wall time is tried.
func Resolve(date Civil, hour, minute int, loc *time.Location) (time.Time, bool) {
	naive := time.Date(date.Year, date.Month, date.Day, hour, minute, 0, 0, time.UTC)
	var first time.Time
	found := false
	for _, probe := range []time.Time{naive.Add(-24 * time.Hour), naive, naive.Add(24 * time.Hour)} {
		_, offset := probe.In(loc).Zone()
		cand := naive.Add(-time.Duration(offset) * time.Second)
		w := cand.In(loc)
		if w.Year() != date.Year || w.Month() != date.Month || w.Day() != date.Day || w.Hour() != hour || w.Minute() != minute {
			continue
		}
		if !found || cand.Before(first) {
			first, found = cand, true
		}
	}
	return first.In(loc), found
}

// Minutes computes the duration of a start/end entry: end on date (or date+1
// when nextDay), both resolved with Resolve. start and end must be valid
// ParseClock input.
func Minutes(date Civil, start, end string, nextDay bool, loc *time.Location) (int, error) {
	sh, sm, ok := ParseClock(start)
	if !ok {
		return 0, ErrStartNonexistent
	}
	eh, em, ok := ParseClock(end)
	if !ok {
		return 0, ErrEndNonexistent
	}
	from, ok := Resolve(date, sh, sm, loc)
	if !ok {
		return 0, ErrStartNonexistent
	}
	endDate := date
	if nextDay {
		endDate = date.next()
	}
	to, ok := Resolve(endDate, eh, em, loc)
	if !ok {
		return 0, ErrEndNonexistent
	}
	if !nextDay && (eh*60+em) <= (sh*60+sm) {
		return 0, ErrEndNotAfterStart
	}
	n := int(to.Sub(from) / time.Minute)
	if n < 1 || n > 1440 {
		return 0, ErrRange
	}
	return n, nil
}
