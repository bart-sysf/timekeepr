package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/config"
)

// TestDeployComposeFiles reads the deployment files as text, so the tests need
// no YAML dependency. CI starts them for real.
func TestDeployComposeFiles(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	compose := read("../../deploy/compose/compose.yaml")
	example := read("../../deploy/compose/.env.example")

	for _, want := range []string{
		"image: ghcr.io/bart-sysf/timekeepr:${TIMEKEEPR_VERSION:?",
		"${TIMEKEEPR_EXTERNAL_ORIGIN:?",
		`"${TIMEKEEPR_BIND:-127.0.0.1:8080}:8080"`,
		"subnet: ${TIMEKEEPR_SUBNET:-172.16.240.0/24}",
		"stop_grace_period: 30s",
		"read_only: true",
		"- ./backups:/backups",
	} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose.yaml lacks %s", want)
		}
	}
	if m := regexp.MustCompile(`(?m)^\s*(build|env_file):`).FindString(compose); m != "" {
		t.Errorf("compose.yaml must not set %q", strings.TrimSpace(m))
	}

	env := map[string]string{}
	for _, line := range strings.Split(example, "\n") {
		if name, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			env[name] = value
		}
	}
	for _, m := range regexp.MustCompile(`\$\{([A-Z_]+)`).FindAllStringSubmatch(compose, -1) {
		if _, ok := env[m[1]]; !ok {
			t.Errorf(".env.example lacks %s", m[1])
		}
	}
	for name, want := range map[string]string{
		"TIMEKEEPR_SUBNET":          "172.16.240.0/24",
		"TIMEKEEPR_TRUSTED_PROXIES": "172.16.240.0/24",
		"TIMEKEEPR_BIND":            "127.0.0.1:8080",
	} {
		if env[name] != want {
			t.Errorf(".env.example %s = %q, want %q", name, env[name], want)
		}
	}
	var container []string
	for _, name := range []string{"TIMEKEEPR_EXTERNAL_ORIGIN", "TIMEKEEPR_TRUSTED_PROXIES", "TIMEKEEPR_LOG_LEVEL"} {
		container = append(container, name+"="+env[name])
	}
	cfg, err := config.Load(container)
	if err != nil {
		t.Fatalf(".env.example: %v", err)
	}
	if err := cfg.CheckServe(); err != nil {
		t.Errorf(".env.example: %v", err)
	}

	if !strings.Contains(read("../../compose.yaml"), "stop_grace_period: 30s") {
		t.Error("compose.yaml lacks stop_grace_period: 30s")
	}
}
