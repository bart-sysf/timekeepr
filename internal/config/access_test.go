package config

import (
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestExternalOriginNormalization(t *testing.T) {
	for in, want := range map[string]string{
		"HTTPS://TimeKeepr.Example.com:443/": "https://timekeepr.example.com",
		"https://timekeepr.example.com":      "https://timekeepr.example.com",
		"https://example.com:8443":           "https://example.com:8443",
		"http://127.0.0.1:8080":              "http://127.0.0.1:8080",
		"http://localhost:80/":               "http://localhost",
		"http://[::1]:9000":                  "http://[::1]:9000",
		"HTTP://LOCALHOST":                   "http://localhost",
	} {
		cfg, err := Load([]string{"TIMEKEEPR_EXTERNAL_ORIGIN=" + in})
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if cfg.ExternalOrigin != want {
			t.Errorf("%q: got %q, want %q", in, cfg.ExternalOrigin, want)
		}
	}
}

func TestExternalOriginErrors(t *testing.T) {
	for _, in := range []string{
		"", "example.com", "http://example.com", "http://192.168.1.5:8080", "ftp://example.com",
		"https://example.com/path", "https://example.com?x=1", "https://example.com?", "https://example.com#frag",
		"https://user@example.com", "https://example.com:0", "https://example.com:99999", "https://",
	} {
		_, err := Load([]string{"TIMEKEEPR_EXTERNAL_ORIGIN=" + in})
		if err == nil || !strings.Contains(err.Error(), "TIMEKEEPR_EXTERNAL_ORIGIN") {
			t.Errorf("%q: got %v, want an error naming the variable", in, err)
		}
	}
}

func TestTrustedProxies(t *testing.T) {
	cfg, err := Load([]string{"TIMEKEEPR_TRUSTED_PROXIES=10.0.0.1, 192.168.0.0/16,::1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("::1/128")}
	if !reflect.DeepEqual(cfg.TrustedProxies, want) {
		t.Fatalf("got %v, want %v", cfg.TrustedProxies, want)
	}
	if cfg, err = Load([]string{"TIMEKEEPR_TRUSTED_PROXIES="}); err != nil || len(cfg.TrustedProxies) != 0 {
		t.Fatalf("empty list: %v %v", cfg.TrustedProxies, err)
	}
	for _, bad := range []string{"nope", "10.0.0.1,", "10.0.0.0/40", "10.0.0.1;10.0.0.2"} {
		if _, err := Load([]string{"TIMEKEEPR_TRUSTED_PROXIES=" + bad}); err == nil || !strings.Contains(err.Error(), "TIMEKEEPR_TRUSTED_PROXIES") {
			t.Errorf("%q: got %v", bad, err)
		}
	}
}

func TestSessionDurations(t *testing.T) {
	cfg, err := Load([]string{"TIMEKEEPR_SESSION_MAX_AGE=24h", "TIMEKEEPR_SESSION_IDLE_TIMEOUT=6h"})
	if err != nil || cfg.SessionMaxAge != 24*time.Hour || cfg.SessionIdleTimeout != 6*time.Hour {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	if cfg, err = Load([]string{"TIMEKEEPR_SESSION_MAX_AGE=24h"}); err != nil || cfg.SessionIdleTimeout != 24*time.Hour {
		t.Fatalf("idle default is capped by max age: %+v, %v", cfg, err)
	}
	for env, name := range map[string]string{
		"TIMEKEEPR_SESSION_MAX_AGE=30m":        "TIMEKEEPR_SESSION_MAX_AGE",
		"TIMEKEEPR_SESSION_MAX_AGE=8761h":      "TIMEKEEPR_SESSION_MAX_AGE",
		"TIMEKEEPR_SESSION_MAX_AGE=soon":       "TIMEKEEPR_SESSION_MAX_AGE",
		"TIMEKEEPR_SESSION_IDLE_TIMEOUT=4m":    "TIMEKEEPR_SESSION_IDLE_TIMEOUT",
		"TIMEKEEPR_SESSION_IDLE_TIMEOUT=1000h": "TIMEKEEPR_SESSION_IDLE_TIMEOUT",
	} {
		if _, err := Load([]string{env}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %v", env, err)
		}
	}
}

func TestCheckServe(t *testing.T) {
	for _, tc := range []struct {
		env []string
		ok  bool
	}{
		{nil, false},
		{[]string{"TIMEKEEPR_DEV=true"}, true},
		{[]string{"TIMEKEEPR_EXTERNAL_ORIGIN=https://example.com"}, true},
		{[]string{"TIMEKEEPR_DEV=false"}, false},
	} {
		cfg, err := Load(tc.env)
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.CheckServe()
		if (err == nil) != tc.ok || (err != nil && !strings.Contains(err.Error(), "TIMEKEEPR_EXTERNAL_ORIGIN")) {
			t.Errorf("%v: got %v", tc.env, err)
		}
	}
}
