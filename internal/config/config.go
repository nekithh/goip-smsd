package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// AuthMode controls GoIP id/pass validation.
type AuthMode string

const (
	AuthNone      AuthMode = "none"
	AuthAllowlist AuthMode = "allowlist"
)

// Config is loaded from the environment.
type Config struct {
	BindHost string
	BindPort int

	// HTTPAddr e.g. "127.0.0.1:8080" or ":8080"
	HTTPAddr   string
	HTTPPublic bool // if true, /healthz and listen addr are suitable for public exposure; still protect /api with API key
	APIKey     string

	SpoolDir string

	PG DBCredentials

	LogLevel string // debug, info, warn, error

	Auth    AuthMode
	Allowed map[string]string // device id -> password

	// Outbound: UDP client to GoIP (device listens, e.g. :9991) — not the same as BIND_PORT (server side for inbound).
	Outbound Outbound
}

// Outbound configures submitting SMS via the GoIP UDP client handshake.
type Outbound struct {
	Enabled  bool
	Host     string
	Port     int
	Password string
	Timeout  time.Duration
}

// DBCredentials for PostgreSQL.
type DBCredentials struct {
	Host     string
	Port     int
	DBName   string
	User     string
	Password string
	// DSN, if set, overrides the fields above (except for migration convenience).
	DSN string
}

// PGDSN returns a libpq connection string.
func (c DBCredentials) PGDSN() string {
	if c.DSN != "" {
		return c.DSN
	}
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		c.Host, c.Port, c.User, c.Password, c.DBName,
	)
}

func parseAllowed(raw string) map[string]string {
	m := make(map[string]string)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" || !strings.Contains(item, "=") {
			continue
		}
		k, v, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		m[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return m
}

// Load reads configuration from the environment. Prefixed keys (GOIP_SMS_) take precedence
// over legacy names (BIND_*, PG_*, etc.) for the same setting.
func Load() (Config, error) {
	c := Config{
		SpoolDir: firstEnv("GOIP_SMS_SPOOL_DIR", "SPOOL_DIR"),
		LogLevel: strings.ToLower(firstEnv("GOIP_SMS_LOG_LEVEL", "LOG_LEVEL")),
		APIKey:   firstEnv("GOIP_SMS_API_KEY", "API_KEY"),
		Auth:     AuthMode(strings.ToLower(firstEnv("GOIP_SMS_AUTH_GOIP", "AUTH_GOIP"))),
	}
	if c.Auth == "" {
		c.Auth = AuthNone
	}
	c.BindHost = firstEnv("GOIP_SMS_BIND_HOST", "BIND_HOST")
	if c.BindHost == "" {
		c.BindHost = "0.0.0.0"
	}
	if c.SpoolDir == "" {
		c.SpoolDir = "/var/lib/goip-sms/spool"
	}
	if c.LogLevel == "" {
		c.LogLevel = "info"
	}

	var err error
	c.BindPort, err = intWithDefault(44444, "GOIP_SMS_BIND_PORT", "BIND_PORT")
	if err != nil {
		return Config{}, err
	}

	if isTruthy(firstEnv("GOIP_SMS_HTTP_PUBLIC", "HTTP_PUBLIC")) {
		c.HTTPPublic = true
	}

	c.PG = DBCredentials{
		Host:     firstEnv("GOIP_SMS_PG_HOST", "PG_HOST"),
		User:     firstEnv("GOIP_SMS_PG_USER", "PG_USER"),
		Password: firstEnv("GOIP_SMS_PG_PASSWORD", "PG_PASSWORD"),
		DBName:   firstEnv("GOIP_SMS_PG_DB", "PG_DB"),
		DSN:      strings.TrimSpace(os.Getenv("GOIP_SMS_DATABASE_URL")),
	}
	if c.PG.Host == "" {
		c.PG.Host = "127.0.0.1"
	}
	if c.PG.User == "" {
		c.PG.User = "goip_sms"
	}
	if c.PG.DBName == "" {
		c.PG.DBName = "goip_sms"
	}
	if c.PG.DSN == "" {
		c.PG.DSN = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	c.HTTPAddr = firstEnv("GOIP_SMS_HTTP_ADDR", "HTTP_ADDR")
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8080"
	}

	c.PG.Port, err = intWithDefault(5432, "GOIP_SMS_PG_PORT", "PG_PORT")
	if err != nil {
		return Config{}, err
	}

	allowRaw := firstEnv("GOIP_SMS_ALLOWED_DEVICES", "ALLOWED_DEVICES")
	if allowRaw == "" {
		allowRaw = firstEnv("GOIP_SMS_ALLOWED_IDS", "ALLOWED_IDS")
	}
	c.Allowed = parseAllowed(allowRaw)

	switch c.Auth {
	case AuthNone, AuthAllowlist:
	default:
		return Config{}, fmt.Errorf("invalid AUTH_GOIP: %q (want none or allowlist)", c.Auth)
	}

	c.Outbound.Enabled = isTruthy(firstEnv("GOIP_SMS_OUTBOUND_ENABLED", "OUTBOUND_ENABLED"))
	c.Outbound.Host = firstEnv("GOIP_SMS_OUTBOUND_HOST", "OUTBOUND_HOST")
	if c.Outbound.Host == "" {
		c.Outbound.Host = firstEnv("GOIP_OUTBOUND_HOST", "")
	}
	c.Outbound.Port, err = intWithDefault(9991, "GOIP_SMS_OUTBOUND_PORT", "OUTBOUND_PORT")
	if err != nil {
		return Config{}, err
	}
	c.Outbound.Password = firstEnv("GOIP_SMS_OUTBOUND_PASSWORD", "OUTBOUND_PASSWORD", "GOIP_OUTBOUND_PASSWORD")
	toms, err := intWithDefault(8000, "GOIP_SMS_OUTBOUND_TIMEOUT_MS", "OUTBOUND_TIMEOUT_MS")
	if err != nil {
		return Config{}, err
	}
	c.Outbound.Timeout = time.Duration(toms) * time.Millisecond

	// DSN from DATABASE_URL: parse for display/migrations (optional)
	if c.PG.DSN != "" {
		if u, err2 := url.Parse(c.PG.DSN); err2 == nil && u.Host != "" {
			c.PG.Host = u.Hostname()
			if p := u.Port(); p != "" {
				_, _ = fmt.Sscan(p, &c.PG.Port)
			}
			if u.Path != "" && u.Path != "/" {
				c.PG.DBName = strings.TrimPrefix(u.Path, "/")
			}
			if u.User != nil {
				c.PG.User = u.User.Username()
				c.PG.Password, _ = u.User.Password()
			}
		}
	}

	return c, nil
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func intWithDefault(def int, keys ...string) (int, error) {
	s := firstEnv(keys...)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid int for %v: %w", keys, err)
	}
	return n, nil
}

func isTruthy(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true" || s == "yes" || s == "on"
}
