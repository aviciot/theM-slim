// Package config parses and validates the process environment (plan §5).
//
// Load is the only entry point. It fails closed: any missing required value,
// unparsable value or out-of-range value is an error and the process must not
// start. In particular MASTER_KEY must be standard base64 of exactly 32 bytes
// (REQ-023).
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// MasterKeyLen is the required decoded length of MASTER_KEY in bytes.
// AES-256 and the HKDF subkeys derived from it (plan §6) need 32 bytes.
const MasterKeyLen = 32

// Config is the validated configuration of one themslim process.
//
// MasterKey holds raw key material; it has no struct tags and must never be
// logged or serialised. String() deliberately omits it.
type Config struct {
	DatabaseURL string
	MasterKey   []byte

	PublicURL   string
	ListenAddr  string
	MetricsAddr string

	TrustedProxies []netip.Prefix

	EnableMockProvider bool
	LogLevel           string

	MaxRequestBodyBytes int64

	UpstreamFirstByteTimeout time.Duration
	StreamIdleTimeout        time.Duration
	StreamMaxDuration        time.Duration

	UpstreamMaxBodyBytes  int64
	UpstreamMaxEventBytes int64

	AnthropicDefaultMaxTokens int

	SessionIdleTimeout time.Duration
	SessionMaxAge      time.Duration

	MockSlowStreamDelay time.Duration
}

// Defaults from plan §5. Exported so tests and docs cannot drift from the code.
const (
	DefaultListenAddr               = ":8080"
	DefaultMetricsAddr              = ":9090"
	DefaultLogLevel                 = "info"
	DefaultMaxRequestBodyBytes      = int64(2097152) // 2 MiB, REQ-013
	DefaultUpstreamFirstByteTimeout = 120 * time.Second
	DefaultStreamIdleTimeout        = 60 * time.Second
	DefaultStreamMaxDuration        = 10 * time.Minute
	DefaultUpstreamMaxBodyBytes     = int64(10485760) // 10 MiB, REQ-015
	DefaultUpstreamMaxEventBytes    = int64(1048576)  // 1 MiB, REQ-015
	DefaultAnthropicMaxTokens       = 4096            // REQ-021b
	DefaultSessionIdleTimeout       = 30 * time.Minute
	DefaultSessionMaxAge            = 12 * time.Hour
	DefaultMockSlowStreamDelay      = time.Second
)

// Getenv looks up one environment variable. os.Getenv satisfies it; tests pass
// a map-backed lookup so they never mutate the real process environment.
type Getenv func(key string) string

// Load reads configuration from the process environment.
func Load() (*Config, error) { return LoadFrom(os.Getenv) }

// LoadFrom reads configuration using the supplied lookup function.
//
// All validation errors are collected so an operator sees every problem at
// once instead of fixing them one restart at a time.
func LoadFrom(get Getenv) (*Config, error) {
	p := &parser{get: get}
	cfg := &Config{}

	cfg.DatabaseURL = p.required("DATABASE_URL")
	cfg.MasterKey = p.masterKey()

	cfg.PublicURL = p.publicURL()
	cfg.ListenAddr = p.str("LISTEN_ADDR", DefaultListenAddr)
	cfg.MetricsAddr = p.str("METRICS_ADDR", DefaultMetricsAddr)

	cfg.TrustedProxies = p.prefixes("TRUSTED_PROXIES")

	cfg.EnableMockProvider = p.boolean("ENABLE_MOCK_PROVIDER", false)
	cfg.LogLevel = p.logLevel()

	cfg.MaxRequestBodyBytes = p.bytes("MAX_REQUEST_BODY_BYTES", DefaultMaxRequestBodyBytes)

	cfg.UpstreamFirstByteTimeout = p.duration("UPSTREAM_FIRST_BYTE_TIMEOUT", DefaultUpstreamFirstByteTimeout)
	cfg.StreamIdleTimeout = p.duration("STREAM_IDLE_TIMEOUT", DefaultStreamIdleTimeout)
	cfg.StreamMaxDuration = p.duration("STREAM_MAX_DURATION", DefaultStreamMaxDuration)

	cfg.UpstreamMaxBodyBytes = p.bytes("UPSTREAM_MAX_BODY_BYTES", DefaultUpstreamMaxBodyBytes)
	cfg.UpstreamMaxEventBytes = p.bytes("UPSTREAM_MAX_EVENT_BYTES", DefaultUpstreamMaxEventBytes)

	cfg.AnthropicDefaultMaxTokens = p.positiveInt("ANTHROPIC_DEFAULT_MAX_TOKENS", DefaultAnthropicMaxTokens)

	cfg.SessionIdleTimeout = p.duration("SESSION_IDLE_TIMEOUT", DefaultSessionIdleTimeout)
	cfg.SessionMaxAge = p.duration("SESSION_MAX_AGE", DefaultSessionMaxAge)

	cfg.MockSlowStreamDelay = p.duration("MOCK_SLOW_STREAM_DELAY", DefaultMockSlowStreamDelay)

	if err := p.err(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// String renders the configuration for diagnostics without the master key.
func (c *Config) String() string {
	return fmt.Sprintf("listen=%s metrics=%s public_url=%q mock=%t log_level=%s master_key=[REDACTED]",
		c.ListenAddr, c.MetricsAddr, c.PublicURL, c.EnableMockProvider, c.LogLevel)
}

// parser accumulates field errors so Load reports all of them together.
type parser struct {
	get  Getenv
	errs []error
}

func (p *parser) fail(key string, format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf("%s: %s", key, fmt.Sprintf(format, args...)))
}

func (p *parser) err() error {
	if len(p.errs) == 0 {
		return nil
	}
	return fmt.Errorf("invalid configuration: %w", errors.Join(p.errs...))
}

// lookup returns the trimmed value and whether it was set to a non-empty value.
func (p *parser) lookup(key string) (string, bool) {
	v := strings.TrimSpace(p.get(key))
	return v, v != ""
}

func (p *parser) required(key string) string {
	v, ok := p.lookup(key)
	if !ok {
		p.fail(key, "is required")
	}
	return v
}

func (p *parser) str(key, def string) string {
	if v, ok := p.lookup(key); ok {
		return v
	}
	return def
}

// masterKey enforces REQ-023: present, standard base64, exactly 32 bytes.
func (p *parser) masterKey() []byte {
	const key = "MASTER_KEY"
	v, ok := p.lookup(key)
	if !ok {
		p.fail(key, "is required: set it to base64 of 32 random bytes (openssl rand -base64 32)")
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		// The error from encoding/base64 can quote offending input, which here
		// is key material. Never include it.
		p.fail(key, "is not valid standard base64")
		return nil
	}
	if len(raw) != MasterKeyLen {
		p.fail(key, "must decode to exactly %d bytes, got %d", MasterKeyLen, len(raw))
		return nil
	}
	return raw
}

// publicURL accepts an empty value (plan §5: fall back to the request's own
// scheme and host) but rejects anything that is not an absolute http(s) URL.
func (p *parser) publicURL() string {
	const key = "PUBLIC_URL"
	v, ok := p.lookup(key)
	if !ok {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil {
		p.fail(key, "is not a valid URL")
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		p.fail(key, "must use http or https, got %q", u.Scheme)
		return ""
	}
	if u.Host == "" {
		p.fail(key, "must include a host")
		return ""
	}
	// Normalise: origin only, no trailing slash, and a lower-case host, so the
	// Origin comparison (REQ-045) has a single canonical form. url.Parse already
	// lower-cases the scheme but preserves host case; browsers always send Origin
	// with a lower-case host, so without this a PUBLIC_URL of "https://GW.Example.com"
	// would fail every Origin check.
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// prefixes parses a comma-separated CIDR list. Empty means "trust nobody".
func (p *parser) prefixes(key string) []netip.Prefix {
	v, ok := p.lookup(key)
	if !ok {
		return nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		pfx, err := netip.ParsePrefix(part)
		if err != nil {
			p.fail(key, "%q is not a valid CIDR", part)
			continue
		}
		out = append(out, pfx.Masked())
	}
	return out
}

func (p *parser) boolean(key string, def bool) bool {
	v, ok := p.lookup(key)
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		p.fail(key, "%q is not a boolean (use true or false)", v)
		return def
	}
	return b
}

var logLevels = map[string]bool{"debug": true, "info": true, "warn": true, "error": true}

func (p *parser) logLevel() string {
	const key = "LOG_LEVEL"
	v, ok := p.lookup(key)
	if !ok {
		return DefaultLogLevel
	}
	lv := strings.ToLower(v)
	if !logLevels[lv] {
		p.fail(key, "%q is not one of debug, info, warn, error", v)
		return DefaultLogLevel
	}
	return lv
}

// bytes parses a positive byte count. Zero and negatives are rejected: a limit
// of 0 would silently disable a security control (REQ-013, REQ-015).
func (p *parser) bytes(key string, def int64) int64 {
	v, ok := p.lookup(key)
	if !ok {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		p.fail(key, "%q is not an integer number of bytes", v)
		return def
	}
	if n <= 0 {
		p.fail(key, "must be greater than 0, got %d", n)
		return def
	}
	return n
}

func (p *parser) positiveInt(key string, def int) int {
	v, ok := p.lookup(key)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		p.fail(key, "%q is not an integer", v)
		return def
	}
	if n <= 0 {
		p.fail(key, "must be greater than 0, got %d", n)
		return def
	}
	return n
}

// duration parses a Go duration such as 120s, 10m or 1h30m.
func (p *parser) duration(key string, def time.Duration) time.Duration {
	v, ok := p.lookup(key)
	if !ok {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		p.fail(key, "%q is not a duration (use forms like 30s, 10m, 12h)", v)
		return def
	}
	if d <= 0 {
		p.fail(key, "must be greater than 0, got %s", d)
		return def
	}
	return d
}
