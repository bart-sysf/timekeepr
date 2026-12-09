package ids

import (
	"strings"
	"testing"
)

func TestNewIsValidAndUnique(t *testing.T) {
	a, b := New(), New()
	if !Valid(a) || !Valid(b) || a == b {
		t.Fatalf("New() = %q, %q", a, b)
	}
	if a[14] != '7' {
		t.Fatalf("%q is not a version 7 UUID", a)
	}
}

func TestValid(t *testing.T) {
	good := "0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55"
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{good, true},
		{strings.ToUpper(good), false},
		{"{" + good + "}", false},
		{strings.ReplaceAll(good, "-", ""), false},
		{"urn:uuid:" + good, false},
		{"", false},
		{"not-a-uuid", false},
	} {
		if got := Valid(tc.in); got != tc.want {
			t.Errorf("Valid(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}
