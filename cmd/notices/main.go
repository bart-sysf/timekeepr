// Command notices writes THIRD_PARTY_NOTICES.md from the Go modules linked into
// ./cmd/timekeepr and the web app's production packages, or checks that the
// committed file is current. Run it from the repository root: make notices.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/notices"
)

const (
	output     = "THIRD_PARTY_NOTICES.md"
	configFile = "notices.json"
	mainModule = "github.com/bart-sysf/timekeepr"
)

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)`)

func main() {
	webLicenses := flag.String("web-licenses", "", "JSON from pnpm licenses list --prod --no-optional --json")
	check := flag.Bool("check", false, "fail when "+output+" is stale, and write nothing")
	flag.Parse()
	if err := run(*webLicenses, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(webLicenses string, check bool) error {
	if webLicenses == "" {
		return errors.New("-web-licenses is required")
	}
	var cfg notices.Config
	data, err := os.ReadFile(configFile)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("%s: %w", configFile, err)
	}

	goroot, err := goOutput(nil, "env", "GOROOT")
	if err != nil {
		return err
	}
	stdlib, err := os.ReadFile(filepath.Join(strings.TrimSpace(goroot), "LICENSE"))
	if err != nil {
		return err
	}
	modules, err := linkedModules()
	if err != nil {
		return err
	}
	paths := slices.Sorted(maps.Keys(modules))
	if err := checkModules(cfg, paths); err != nil {
		return err
	}

	components := []notices.Component{{Name: "Go standard library", Source: "Go", License: "BSD-3-Clause",
		Files: []notices.File{{Name: "LICENSE", Text: string(stdlib)}}}}
	for _, path := range paths {
		files, err := readLicenseFiles(modules[path])
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		components = append(components, notices.Component{Name: path, Source: "Go module", License: cfg.Go[path], Files: files})
	}

	if data, err = os.ReadFile(webLicenses); err != nil {
		return err
	}
	web, err := notices.ParsePnpm(data, readLicenseFiles)
	if err != nil {
		return err
	}
	for _, c := range web {
		if err := notices.CheckLicense(c.Name, c.License, cfg.Allowed); err != nil {
			return err
		}
	}

	rendered := notices.Render(append(components, web...))
	if !check {
		return os.WriteFile(output, rendered, 0o644)
	}
	current, err := os.ReadFile(output)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(current, rendered) {
		return errors.New(output + " is stale; run make notices")
	}
	return nil
}

// checkModules holds notices.json to exactly the linked modules and their
// reviewed, allowed licenses.
func checkModules(cfg notices.Config, modules []string) error {
	for _, m := range modules {
		expr, ok := cfg.Go[m]
		if !ok {
			return fmt.Errorf("%s: no reviewed license for %s", configFile, m)
		}
		if err := notices.CheckLicense(m, expr, cfg.Allowed); err != nil {
			return err
		}
	}
	for _, m := range slices.Sorted(maps.Keys(cfg.Go)) {
		if !slices.Contains(modules, m) {
			return fmt.Errorf("%s: %s is not in the binary; remove it", configFile, m)
		}
	}
	return nil
}

// goListEnv selects the image's build target, whatever the host is.
func goListEnv(environ []string) []string {
	target := []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0"}
	out := slices.DeleteFunc(slices.Clone(environ), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return name == "GOOS" || name == "GOARCH" || name == "CGO_ENABLED"
	})
	return append(out, target...)
}

// linkedModules maps each module linked into the binary to its directory.
func linkedModules() (map[string]string, error) {
	out, err := goOutput(goListEnv(os.Environ()), "list", "-deps", "-f", `{{with .Module}}{{.Path}}{{"\t"}}{{.Dir}}{{end}}`, "./cmd/timekeepr")
	if err != nil {
		return nil, err
	}
	modules := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		path, dir, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok && path != mainModule {
			modules[path] = dir
		}
	}
	return modules, nil
}

// goOutput runs the go command; a nil env keeps this process's environment.
func goOutput(env []string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Env, cmd.Stderr = env, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %w", args[0], err)
	}
	return string(out), nil
}

// readLicenseFiles returns the license files in a package root, sorted by name.
func readLicenseFiles(dir string) ([]notices.File, error) {
	entries, err := os.ReadDir(dir) // sorted by name in byte order
	if err != nil {
		return nil, err
	}
	var files []notices.File
	for _, e := range entries {
		if e.IsDir() || !licenseFile.MatchString(e.Name()) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		files = append(files, notices.File{Name: e.Name(), Text: string(text)})
	}
	return files, nil
}
