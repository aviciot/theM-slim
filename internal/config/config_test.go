package config_test

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/aviciot/theM-slim/internal/config"
)

// testMasterKey returns a freshly generated, throwaway base64 MASTER_KEY of n
// decoded bytes. Keys are generated per call so no key material is ever
// committed to the repository.
func testMasterKey(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// envOf turns a map into a config.Getenv, so tests never touch the real
// process environment and can run in parallel.
func envOf(m map[string]string) config.Getenv {
	return func(k string) string { return m[k] }
}

// baseEnv is a minimal valid environment: only the two required vars.
func baseEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"DATABASE_URL": "postgres://u:p@localhost:5432/themslim",
		"MASTER_KEY":   testMasterKey(t, config.MasterKeyLen),
	}
}

// TestREQ023_StartupRefusesMissingMasterKey asserts the service refuses to
// start when MASTER_KEY is absent or blank (REQ-023).
func TestREQ023_StartupRefusesMissingMasterKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value string
		set   bool
	}{
		{name: "unset", set: false},
		{name: "empty", value: "", set: true},
		{name: "whitespace only", value: "   ", set: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := baseEnv(t)
			delete(env, "MASTER_KEY")
			if tc.set {
				env["MASTER_KEY"] = tc.value
			}

			cfg, err := config.LoadFrom(envOf(env))
			if err == nil {
				t.Fatalf("REQ-023: expected startup to fail without MASTER_KEY, got config %v", cfg)
			}
			if cfg != nil {
				t.Errorf("REQ-023: expected nil config on error, got %v", cfg)
			}
			if !strings.Contains(err.Error(), "MASTER_KEY") {
				t.Errorf("REQ-023: error should name MASTER_KEY, got %q", err)
			}
		})
	}
}

// TestREQ023_StartupRefusesMasterKeyNot32Bytes asserts the service refuses to
// start when MASTER_KEY is not standard base64 of exactly 32 bytes (REQ-023).
func TestREQ023_StartupRefusesMasterKeyNot32Bytes(t *testing.T) {
	t.Parallel()

	t.Run("not base64", func(t *testing.T) {
		t.Parallel()
		for _, bad := range []string{
			"not-base64-at-all!!",
			"****************************************",
			strings.Repeat("A", 43) + "=" + "=", // malformed padding
		} {
			env := baseEnv(t)
			env["MASTER_KEY"] = bad
			if _, err := config.LoadFrom(envOf(env)); err == nil {
				t.Errorf("REQ-023: expected error for non-base64 MASTER_KEY %q", bad)
			}
		}
	})

	t.Run("base64 of wrong length", func(t *testing.T) {
		t.Parallel()
		for _, n := range []int{0, 1, 16, 31, 33, 64} {
			env := baseEnv(t)
			env["MASTER_KEY"] = testMasterKey(t, n)

			_, err := config.LoadFrom(envOf(env))
			if err == nil {
				t.Errorf("REQ-023: expected error for MASTER_KEY of %d bytes", n)
				continue
			}
			if !strings.Contains(err.Error(), "MASTER_KEY") {
				t.Errorf("REQ-023: error for %d bytes should name MASTER_KEY, got %q", n, err)
			}
		}
	})

	t.Run("url-safe base64 rejected", func(t *testing.T) {
		t.Parallel()
		// Plan §5 fixes standard base64. A url-safe encoding containing - or _
		// must not be accepted as an alternative spelling.
		raw := make([]byte, config.MasterKeyLen)
		for i := range raw {
			raw[i] = byte(i * 7) // deterministic, produces - and _ in url-safe form
		}
		urlSafe := base64.URLEncoding.EncodeToString(raw)
		if !strings.ContainsAny(urlSafe, "-_") {
			t.Skip("fixture did not produce url-safe-specific characters")
		}
		env := baseEnv(t)
		env["MASTER_KEY"] = urlSafe
		if _, err := config.LoadFrom(envOf(env)); err == nil {
			t.Errorf("REQ-023: expected url-safe base64 %q to be rejected", urlSafe)
		}
	})

	t.Run("valid 32 bytes accepted", func(t *testing.T) {
		t.Parallel()
		env := baseEnv(t)
		cfg, err := config.LoadFrom(envOf(env))
		if err != nil {
			t.Fatalf("REQ-023: valid 32-byte MASTER_KEY must be accepted, got %v", err)
		}
		if got := len(cfg.MasterKey); got != config.MasterKeyLen {
			t.Errorf("REQ-023: MasterKey length = %d, want %d", got, config.MasterKeyLen)
		}
		want, err := base64.StdEncoding.DecodeString(env["MASTER_KEY"])
		if err != nil {
			t.Fatalf("decode fixture: %v", err)
		}
		if string(cfg.MasterKey) != string(want) {
			t.Error("REQ-023: decoded MasterKey does not match the configured value")
		}
	})
}

// TestREQ023_MasterKeyNeverInErrorsOrString asserts no code path leaks the key
// material into an error message or the diagnostic String() form (REQ-023).
func TestREQ023_MasterKeyNeverInErrorsOrString(t *testing.T) {
	t.Parallel()

	secret := testMasterKey(t, 31) // wrong length, so Load fails and must report it
	env := baseEnv(t)
	env["MASTER_KEY"] = secret

	_, err := config.LoadFrom(envOf(env))
	if err == nil {
		t.Fatal("REQ-023: expected an error for a 31-byte key")
	}
	if strings.Contains(err.Error(), secret) {
		t.Error("REQ-023: error message leaked the MASTER_KEY value")
	}

	valid := baseEnv(t)
	cfg, err := config.LoadFrom(envOf(valid))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if strings.Contains(cfg.String(), valid["MASTER_KEY"]) {
		t.Error("REQ-023: Config.String leaked the MASTER_KEY value")
	}
	if !strings.Contains(cfg.String(), "[REDACTED]") {
		t.Errorf("REQ-023: Config.String should redact the key, got %q", cfg.String())
	}
}

// TestREQ023_DatabaseURLRequired asserts the other required variable also
// stops startup, and that several problems are reported at once.
func TestREQ023_DatabaseURLRequired(t *testing.T) {
	t.Parallel()

	_, err := config.LoadFrom(envOf(map[string]string{}))
	if err == nil {
		t.Fatal("expected an error with an empty environment")
	}
	for _, want := range []string{"DATABASE_URL", "MASTER_KEY"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should name %s, got %q", want, err)
		}
	}
}

// TestREQ013_REQ014_REQ015_LimitDefaultsAndOverrides asserts every limit in
// plan §5 has the documented default (REQ-013 body limit, REQ-014 timeouts,
// REQ-015 upstream caps) and that each one is overridable by its env var.
func TestREQ013_REQ014_REQ015_LimitDefaultsAndOverrides(t *testing.T) {
	t.Parallel()

	t.Run("defaults match plan section 5", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.LoadFrom(envOf(baseEnv(t)))
		if err != nil {
			t.Fatalf("load: %v", err)
		}

		checks := []struct {
			req  string
			name string
			got  any
			want any
		}{
			{"REQ-013", "MAX_REQUEST_BODY_BYTES", cfg.MaxRequestBodyBytes, int64(2097152)},
			{"REQ-014", "UPSTREAM_FIRST_BYTE_TIMEOUT", cfg.UpstreamFirstByteTimeout, 120 * time.Second},
			{"REQ-014", "STREAM_IDLE_TIMEOUT", cfg.StreamIdleTimeout, 60 * time.Second},
			{"REQ-014", "STREAM_MAX_DURATION", cfg.StreamMaxDuration, 10 * time.Minute},
			{"REQ-015", "UPSTREAM_MAX_BODY_BYTES", cfg.UpstreamMaxBodyBytes, int64(10485760)},
			{"REQ-015", "UPSTREAM_MAX_EVENT_BYTES", cfg.UpstreamMaxEventBytes, int64(1048576)},
			{"plan §5", "LISTEN_ADDR", cfg.ListenAddr, ":8080"},
			{"plan §5", "METRICS_ADDR", cfg.MetricsAddr, ":9090"},
			{"plan §5", "LOG_LEVEL", cfg.LogLevel, "info"},
			{"plan §5", "PUBLIC_URL", cfg.PublicURL, ""},
			{"plan §5", "ENABLE_MOCK_PROVIDER", cfg.EnableMockProvider, false},
			{"REQ-021b", "ANTHROPIC_DEFAULT_MAX_TOKENS", cfg.AnthropicDefaultMaxTokens, 4096},
			{"REQ-043", "SESSION_IDLE_TIMEOUT", cfg.SessionIdleTimeout, 30 * time.Minute},
			{"REQ-043", "SESSION_MAX_AGE", cfg.SessionMaxAge, 12 * time.Hour},
			{"REQ-022", "MOCK_SLOW_STREAM_DELAY", cfg.MockSlowStreamDelay, time.Second},
		}
		for _, c := range checks {
			if c.got != c.want {
				t.Errorf("%s: default %s = %v, want %v", c.req, c.name, c.got, c.want)
			}
		}
		if len(cfg.TrustedProxies) != 0 {
			t.Errorf("plan §5: default TRUSTED_PROXIES = %v, want empty (trust nobody)", cfg.TrustedProxies)
		}
	})

	t.Run("env overrides are honoured", func(t *testing.T) {
		t.Parallel()
		env := baseEnv(t)
		env["MAX_REQUEST_BODY_BYTES"] = "4096"
		env["UPSTREAM_FIRST_BYTE_TIMEOUT"] = "5s"
		env["STREAM_IDLE_TIMEOUT"] = "7s"
		env["STREAM_MAX_DURATION"] = "90s"
		env["UPSTREAM_MAX_BODY_BYTES"] = "1024"
		env["UPSTREAM_MAX_EVENT_BYTES"] = "512"
		env["LISTEN_ADDR"] = "127.0.0.1:1234"
		env["METRICS_ADDR"] = "127.0.0.1:5678"
		env["LOG_LEVEL"] = "debug"
		env["ENABLE_MOCK_PROVIDER"] = "true"
		env["ANTHROPIC_DEFAULT_MAX_TOKENS"] = "256"
		env["SESSION_IDLE_TIMEOUT"] = "1m"
		env["SESSION_MAX_AGE"] = "2h"
		env["MOCK_SLOW_STREAM_DELAY"] = "10ms"

		cfg, err := config.LoadFrom(envOf(env))
		if err != nil {
			t.Fatalf("load: %v", err)
		}

		checks := []struct {
			req  string
			name string
			got  any
			want any
		}{
			{"REQ-013", "MAX_REQUEST_BODY_BYTES", cfg.MaxRequestBodyBytes, int64(4096)},
			{"REQ-014", "UPSTREAM_FIRST_BYTE_TIMEOUT", cfg.UpstreamFirstByteTimeout, 5 * time.Second},
			{"REQ-014", "STREAM_IDLE_TIMEOUT", cfg.StreamIdleTimeout, 7 * time.Second},
			{"REQ-014", "STREAM_MAX_DURATION", cfg.StreamMaxDuration, 90 * time.Second},
			{"REQ-015", "UPSTREAM_MAX_BODY_BYTES", cfg.UpstreamMaxBodyBytes, int64(1024)},
			{"REQ-015", "UPSTREAM_MAX_EVENT_BYTES", cfg.UpstreamMaxEventBytes, int64(512)},
			{"plan §5", "LISTEN_ADDR", cfg.ListenAddr, "127.0.0.1:1234"},
			{"plan §5", "METRICS_ADDR", cfg.MetricsAddr, "127.0.0.1:5678"},
			{"plan §5", "LOG_LEVEL", cfg.LogLevel, "debug"},
			{"plan §5", "ENABLE_MOCK_PROVIDER", cfg.EnableMockProvider, true},
			{"REQ-021b", "ANTHROPIC_DEFAULT_MAX_TOKENS", cfg.AnthropicDefaultMaxTokens, 256},
			{"REQ-043", "SESSION_IDLE_TIMEOUT", cfg.SessionIdleTimeout, time.Minute},
			{"REQ-043", "SESSION_MAX_AGE", cfg.SessionMaxAge, 2 * time.Hour},
			{"REQ-022", "MOCK_SLOW_STREAM_DELAY", cfg.MockSlowStreamDelay, 10 * time.Millisecond},
		}
		for _, c := range checks {
			if c.got != c.want {
				t.Errorf("%s: override %s = %v, want %v", c.req, c.name, c.got, c.want)
			}
		}
	})

	t.Run("invalid limits are rejected", func(t *testing.T) {
		t.Parallel()
		// A limit that fails to parse, or that is zero or negative, must stop
		// startup rather than silently disabling a REQ-013/014/015 control.
		bad := []struct{ key, value string }{
			{"MAX_REQUEST_BODY_BYTES", "0"},
			{"MAX_REQUEST_BODY_BYTES", "-1"},
			{"MAX_REQUEST_BODY_BYTES", "2MB"},
			{"UPSTREAM_MAX_BODY_BYTES", "0"},
			{"UPSTREAM_MAX_EVENT_BYTES", "abc"},
			{"UPSTREAM_FIRST_BYTE_TIMEOUT", "120"},
			{"UPSTREAM_FIRST_BYTE_TIMEOUT", "0s"},
			{"STREAM_IDLE_TIMEOUT", "-5s"},
			{"STREAM_MAX_DURATION", "ten minutes"},
			{"ANTHROPIC_DEFAULT_MAX_TOKENS", "0"},
			{"SESSION_MAX_AGE", "forever"},
			{"LOG_LEVEL", "verbose"},
			{"ENABLE_MOCK_PROVIDER", "yes-please"},
		}
		for _, b := range bad {
			env := baseEnv(t)
			env[b.key] = b.value
			_, err := config.LoadFrom(envOf(env))
			if err == nil {
				t.Errorf("expected %s=%q to be rejected", b.key, b.value)
				continue
			}
			if !strings.Contains(err.Error(), b.key) {
				t.Errorf("error for %s=%q should name the variable, got %q", b.key, b.value, err)
			}
		}
	})
}

// TestPublicURLAndTrustedProxies covers the remaining plan §5 variables whose
// REQs (REQ-045 Origin, REQ-047 proxies) are implemented in later tasks; here
// only parsing and normalisation are asserted.
func TestPublicURLAndTrustedProxies(t *testing.T) {
	t.Parallel()

	t.Run("public url normalised to origin", func(t *testing.T) {
		t.Parallel()
		cases := map[string]string{
			"https://gw.example.com":          "https://gw.example.com",
			"https://gw.example.com/":         "https://gw.example.com",
			"http://10.0.0.5:8080/admin/path": "http://10.0.0.5:8080",
			// REQ-045: browsers always send Origin with a lower-case host, so the
			// stored origin must be lower-cased or every Origin check fails.
			"https://GW.Example.COM":            "https://gw.example.com",
			"HTTPS://Gateway.Example.Com/admin": "https://gateway.example.com",
			"https://MiXeD.example.com:8443":    "https://mixed.example.com:8443",
		}
		for in, want := range cases {
			env := baseEnv(t)
			env["PUBLIC_URL"] = in
			cfg, err := config.LoadFrom(envOf(env))
			if err != nil {
				t.Errorf("PUBLIC_URL=%q: unexpected error %v", in, err)
				continue
			}
			if cfg.PublicURL != want {
				t.Errorf("PUBLIC_URL=%q -> %q, want %q", in, cfg.PublicURL, want)
			}
		}
	})

	t.Run("invalid public url rejected", func(t *testing.T) {
		t.Parallel()
		for _, in := range []string{"ftp://example.com", "gw.example.com", "https://"} {
			env := baseEnv(t)
			env["PUBLIC_URL"] = in
			if _, err := config.LoadFrom(envOf(env)); err == nil {
				t.Errorf("expected PUBLIC_URL=%q to be rejected", in)
			}
		}
	})

	t.Run("trusted proxies parsed as CIDRs", func(t *testing.T) {
		t.Parallel()
		env := baseEnv(t)
		env["TRUSTED_PROXIES"] = "10.0.0.0/8, 192.168.1.0/24 ,fd00::/8"
		cfg, err := config.LoadFrom(envOf(env))
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if len(cfg.TrustedProxies) != 3 {
			t.Fatalf("TrustedProxies = %v, want 3 entries", cfg.TrustedProxies)
		}
		if got := cfg.TrustedProxies[0].String(); got != "10.0.0.0/8" {
			t.Errorf("first prefix = %q, want 10.0.0.0/8", got)
		}
	})

	t.Run("invalid trusted proxy rejected", func(t *testing.T) {
		t.Parallel()
		for _, in := range []string{"10.0.0.1", "not-a-cidr", "10.0.0.0/33"} {
			env := baseEnv(t)
			env["TRUSTED_PROXIES"] = in
			if _, err := config.LoadFrom(envOf(env)); err == nil {
				t.Errorf("expected TRUSTED_PROXIES=%q to be rejected", in)
			}
		}
	})
}
