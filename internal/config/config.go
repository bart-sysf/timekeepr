// Package config reads TimeKeepr's configuration from environment variables.
package config

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const prefix = "TIMEKEEPR_"

// Config is the validated server configuration.
type Config struct {
	Listen    string
	DataDir   string
	LogLevel  string
	LogFormat string
	// Dev is validated but changes no behavior in M0; it is for local
	// development only.
	Dev bool
}

// Load parses os.Environ()-style entries. Any TIMEKEEPR_ variable that is not
// a known setting, and any invalid value, is an error naming the variable.
func Load(environ []string) (Config, error) {
	cfg := Config{Listen: ":8080", DataDir: "/data", LogLevel: "info", LogFormat: "json"}
	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		switch name {
		case prefix + "LISTEN":
			_, port, err := net.SplitHostPort(value)
			if err != nil {
				return Config{}, fmt.Errorf("config: %s must be host:port or :port", name)
			}
			if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
				return Config{}, fmt.Errorf("config: %s needs a numeric port from 1 to 65535", name)
			}
			cfg.Listen = value
		case prefix + "DATA_DIR":
			if value == "" {
				return Config{}, fmt.Errorf("config: %s must not be empty", name)
			}
			cfg.DataDir = value
		case prefix + "LOG_LEVEL":
			if !oneOf(value, "debug", "info", "warn", "error") {
				return Config{}, fmt.Errorf("config: %s must be debug, info, warn or error", name)
			}
			cfg.LogLevel = value
		case prefix + "LOG_FORMAT":
			if !oneOf(value, "json", "text") {
				return Config{}, fmt.Errorf("config: %s must be json or text", name)
			}
			cfg.LogFormat = value
		case prefix + "DEV":
			if !oneOf(value, "true", "false") {
				return Config{}, fmt.Errorf("config: %s must be true or false", name)
			}
			cfg.Dev = value == "true"
		default:
			return Config{}, fmt.Errorf("config: unknown variable %s", name)
		}
	}
	return cfg, nil
}

func oneOf(value string, allowed ...string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}
