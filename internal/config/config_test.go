package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Listen: ":8080", DataDir: "/data", LogLevel: "info", LogFormat: "json", Dev: false,
		SessionMaxAge: 720 * time.Hour, SessionIdleTimeout: 168 * time.Hour}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadValues(t *testing.T) {
	cfg, err := Load([]string{
		"PATH=/usr/bin",
		"TIMEKEEPR_LISTEN=127.0.0.1:9000",
		"TIMEKEEPR_DATA_DIR=/tmp/x",
		"TIMEKEEPR_LOG_LEVEL=debug",
		"TIMEKEEPR_LOG_FORMAT=text",
		"TIMEKEEPR_DEV=true",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Listen: "127.0.0.1:9000", DataDir: "/tmp/x", LogLevel: "debug", LogFormat: "text", Dev: true,
		SessionMaxAge: 720 * time.Hour, SessionIdleTimeout: 168 * time.Hour}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		env  string
		want string
	}{
		{"TIMEKEEPR_LISTN=:1", "config: unknown variable TIMEKEEPR_LISTN"},
		{"TIMEKEEPR_LISTEN=localhost", "TIMEKEEPR_LISTEN"},
		{"TIMEKEEPR_LISTEN=:http", "TIMEKEEPR_LISTEN"},
		{"TIMEKEEPR_LISTEN=", "TIMEKEEPR_LISTEN"},
		{"TIMEKEEPR_DATA_DIR=", "TIMEKEEPR_DATA_DIR"},
		{"TIMEKEEPR_BACKUP_DIR=", "config: TIMEKEEPR_BACKUP_DIR must not be empty"},
		{"TIMEKEEPR_LOG_LEVEL=loud", "TIMEKEEPR_LOG_LEVEL"},
		{"TIMEKEEPR_LOG_FORMAT=xml", "TIMEKEEPR_LOG_FORMAT"},
		{"TIMEKEEPR_DEV=yes", "TIMEKEEPR_DEV"},
		{"TIMEKEEPR_DEV=True", "TIMEKEEPR_DEV"},
	}
	for _, tt := range tests {
		_, err := Load([]string{tt.env})
		if err == nil {
			t.Errorf("%s: expected an error", tt.env)
			continue
		}
		if !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: error %q should be one line containing %q", tt.env, err, tt.want)
		}
	}
}

func TestPreUpgradeBackupDir(t *testing.T) {
	for _, tt := range []struct {
		env  []string
		want string
	}{
		{[]string{"TIMEKEEPR_DATA_DIR=/data"}, "/data"},
		{[]string{"TIMEKEEPR_DATA_DIR=/data", "TIMEKEEPR_BACKUP_DIR=/backups"}, "/backups"},
	} {
		cfg, err := Load(tt.env)
		if err != nil {
			t.Fatalf("%v: %v", tt.env, err)
		}
		if got := cfg.PreUpgradeBackupDir(); got != tt.want {
			t.Errorf("%v: got %q, want %q", tt.env, got, tt.want)
		}
	}
}
