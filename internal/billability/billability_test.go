package billability

import "testing"

func ptr(b bool) *bool { return &b }

func TestResolveTimeAllCombinations(t *testing.T) {
	states := []struct {
		name string
		v    *bool
	}{{"none", nil}, {"true", ptr(true)}, {"false", ptr(false)}}
	for _, project := range []bool{true, false} {
		for _, wt := range states {
			for _, entry := range states {
				want := project
				if wt.v != nil {
					want = *wt.v
				}
				if entry.v != nil {
					want = *entry.v
				}
				if got := ResolveTime(project, wt.v, entry.v); got != want {
					t.Errorf("project=%v workType=%s entry=%s: got %v, want %v", project, wt.name, entry.name, got, want)
				}
			}
		}
	}
}

// TestSpecRows pins the five rows of SPEC §3.3 verbatim.
func TestSpecRows(t *testing.T) {
	rows := []struct {
		project   bool
		wt, entry *bool
		want      bool
	}{
		{true, nil, nil, true},
		{true, ptr(false), nil, false},
		{false, ptr(true), nil, true},
		{false, nil, ptr(true), true},
		{true, ptr(true), ptr(false), false},
	}
	for i, r := range rows {
		if got := ResolveTime(r.project, r.wt, r.entry); got != r.want {
			t.Errorf("SPEC row %d: got %v, want %v", i+1, got, r.want)
		}
	}
	if ResolveTime(true, nil, ptr(false)) {
		t.Error("an entry override of false must win")
	}
}

func TestResolveMileage(t *testing.T) {
	for _, project := range []bool{true, false} {
		if got := ResolveMileage(project, nil); got != project {
			t.Errorf("default %v: got %v", project, got)
		}
		for _, entry := range []bool{true, false} {
			if got := ResolveMileage(project, ptr(entry)); got != entry {
				t.Errorf("default %v entry %v: got %v", project, entry, got)
			}
		}
	}
}
