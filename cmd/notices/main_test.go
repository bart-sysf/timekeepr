package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/notices"
)

func TestCheckModules(t *testing.T) {
	cfg := notices.Config{Allowed: []string{"MIT"}, Go: map[string]string{"example.com/a": "MIT"}}
	if err := checkModules(cfg, []string{"example.com/a"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		goMap   map[string]string
		modules []string
		want    string
	}{
		{map[string]string{}, []string{"example.com/a"}, "notices.json: no reviewed license for example.com/a"},
		{map[string]string{"example.com/a": "MIT"}, nil, "notices.json: example.com/a is not in the binary; remove it"},
		{map[string]string{"example.com/a": "GPL-3.0"}, []string{"example.com/a"}, "example.com/a: license GPL-3.0 is not allowed"},
	} {
		err := checkModules(notices.Config{Allowed: []string{"MIT"}, Go: tc.goMap}, tc.modules)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%v, want %s", err, tc.want)
		}
	}
}

func TestGoListEnv(t *testing.T) {
	got := goListEnv([]string{"GOOS=darwin", "PATH=/bin"})
	for _, want := range []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "PATH=/bin"} {
		if !slices.Contains(got, want) {
			t.Errorf("%v lacks %s", got, want)
		}
	}
	if slices.Contains(got, "GOOS=darwin") {
		t.Errorf("%v keeps the host's GOOS", got)
	}
}

func TestReadLicenseFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"license.txt", "NOTICE", "COPYING", "Licence.md", "README.md", "unlicense"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "LICENSES"), 0o700); err != nil {
		t.Fatal(err)
	}
	files, err := readLicenseFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	if want := []string{"COPYING", "Licence.md", "NOTICE", "license.txt"}; !slices.Equal(names, want) {
		t.Fatalf("%v, want %v", names, want)
	}
}
