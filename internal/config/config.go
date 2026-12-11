// Package config reads TimeKeepr's configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const prefix = "TIMEKEEPR_"

// Config is the validated server configuration.
type Config struct {
	Listen  string
	DataDir string
	// BackupDir is where the server and CLI write the automatic pre-upgrade
	// backup; empty means DataDir.
	BackupDir string
	LogLevel  string
	LogFormat string
	// Dev allows the server to start without an external origin; it is for
	// local development only.
	Dev bool
	// ExternalOrigin is the normalized scheme://host[:port] the browser uses.
	ExternalOrigin string
	// TrustedProxies are the peers whose X-Forwarded-For header is honoured.
	TrustedProxies     []netip.Prefix
	SessionMaxAge      time.Duration
	SessionIdleTimeout time.Duration
}

const (
	defaultSessionMaxAge      = 720 * time.Hour
	defaultSessionIdleTimeout = 168 * time.Hour
)

// Load parses os.Environ()-style entries. Any TIMEKEEPR_ variable that is not
// a known setting, and any invalid value, is an error naming the variable.
func Load(environ []string) (Config, error) {
	cfg := Config{Listen: ":8080", DataDir: "/data", LogLevel: "info", LogFormat: "json",
		SessionMaxAge: defaultSessionMaxAge, SessionIdleTimeout: defaultSessionIdleTimeout}
	idleSet := false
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
		case prefix + "BACKUP_DIR":
			if value == "" {
				return Config{}, fmt.Errorf("config: %s must not be empty", name)
			}
			cfg.BackupDir = value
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
		case prefix + "EXTERNAL_ORIGIN":
			origin, err := parseOrigin(value)
			if err != nil {
				return Config{}, fmt.Errorf("config: %s %w", name, err)
			}
			cfg.ExternalOrigin = origin
		case prefix + "TRUSTED_PROXIES":
			proxies, err := parseProxies(value)
			if err != nil {
				return Config{}, fmt.Errorf("config: %s %w", name, err)
			}
			cfg.TrustedProxies = proxies
		case prefix + "SESSION_MAX_AGE":
			d, err := time.ParseDuration(value)
			if err != nil || d < time.Hour || d > 8760*time.Hour {
				return Config{}, fmt.Errorf("config: %s must be a duration from 1h to 8760h", name)
			}
			cfg.SessionMaxAge = d
		case prefix + "SESSION_IDLE_TIMEOUT":
			d, err := time.ParseDuration(value)
			if err != nil || d < 5*time.Minute {
				return Config{}, fmt.Errorf("config: %s must be a duration of at least 5m and at most %s", name, prefix+"SESSION_MAX_AGE")
			}
			cfg.SessionIdleTimeout = d
			idleSet = true
		default:
			return Config{}, fmt.Errorf("config: unknown variable %s", name)
		}
	}
	if !idleSet {
		cfg.SessionIdleTimeout = min(defaultSessionIdleTimeout, cfg.SessionMaxAge)
	}
	if cfg.SessionIdleTimeout > cfg.SessionMaxAge {
		return Config{}, fmt.Errorf("config: %sSESSION_IDLE_TIMEOUT must be a duration of at least 5m and at most %sSESSION_MAX_AGE (%s)",
			prefix, prefix, cfg.SessionMaxAge)
	}
	return cfg, nil
}

// PreUpgradeBackupDir is the directory for the automatic pre-upgrade backup.
func (c Config) PreUpgradeBackupDir() string {
	if c.BackupDir != "" {
		return c.BackupDir
	}
	return c.DataDir
}

// CheckServe reports whether the configuration can run the server: it needs
// an external origin unless development mode is on. The CLI does not call it.
func (c Config) CheckServe() error {
	if c.ExternalOrigin == "" && !c.Dev {
		return errors.New("config: " + prefix + "EXTERNAL_ORIGIN is required unless " + prefix + "DEV=true")
	}
	return nil
}

// parseOrigin validates https://host[:port], or http:// for a loopback host,
// and returns it as lowercase scheme://host[:port] without a default port.
func parseOrigin(value string) (string, error) {
	const hint = "must be https://host[:port], or http:// with host localhost, 127.0.0.1 or [::1], without path, query or userinfo"
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		strings.Contains(value, "#") || (u.Path != "" && u.Path != "/") || u.Opaque != "" {
		return "", errors.New(hint)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", errors.New(hint)
	}
	switch scheme {
	case "https":
	case "http":
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return "", errors.New(hint)
		}
	default:
		return "", errors.New(hint)
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New(hint)
		}
	}
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, nil
}

// parseProxies parses a comma-separated list of IPs and CIDRs.
func parseProxies(value string) ([]netip.Prefix, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if strings.Contains(item, "/") {
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, errors.New("must be a comma-separated list of IP addresses or CIDR ranges")
			}
			out = append(out, p)
			continue
		}
		a, err := netip.ParseAddr(item)
		if err != nil {
			return nil, errors.New("must be a comma-separated list of IP addresses or CIDR ranges")
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func oneOf(value string, allowed ...string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}
