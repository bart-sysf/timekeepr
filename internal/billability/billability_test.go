package billability

import "testing"

func ptr(b bool) *bool { return &b }

func TestResolveTimeAllCombinations(t *testing.T) {
	T, F := ptr(true), ptr(false)
	// project default, work-type override, entry override, resolved: all 18 combinations written out.
	table := []struct {
		project   bool
		wt, entry *bool
		want      bool
	}{
		{true, nil, nil, true}, {true, nil, T, true}, {true, nil, F, false},
		{true, T, nil, true}, {true, T, T, true}, {true, T, F, false},
		{true, F, nil, false}, {true, F, T, true}, {true, F, F, false},
		{false, nil, nil, false}, {false, nil, T, true}, {false, nil, F, false},
		{false, T, nil, true}, {false, T, T, true}, {false, T, F, false},
		{false, F, nil, false}, {false, F, T, true}, {false, F, F, false},
	}
	for i, r := range table {
		if got := ResolveTime(r.project, r.wt, r.entry); got != r.want {
			t.Errorf("row %d: got %v, want %v", i+1, got, r.want)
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
