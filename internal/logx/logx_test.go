package logx

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func lines(t *testing.T, b *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not a JSON line: %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

// TestREQ064_RedactsSecretNamedAttrs asserts secret-named attributes never
// reach the output, at top level, inside groups and via With.
func TestREQ064_RedactsSecretNamedAttrs(t *testing.T) {
	const secret = "s3cr3t-value-123"
	var buf bytes.Buffer
	log := New(&buf, "info")

	log.Info("login",
		"password", secret, "api_key", secret, "Authorization", secret,
		"access_token", secret, "Set-Cookie", secret, "session_id", secret,
		"apiKey", secret, "provider_key", secret, "database_url", secret,
		"client_secret", secret,
		"user", "alice", "prompt_tokens", 12,
	)
	log.With("cookie", secret).Info("with")
	log.WithGroup("req").Info("grouped", "token", secret, "path", "/x")

	if strings.Contains(buf.String(), secret) {
		t.Fatalf("secret value leaked:\n%s", buf.String())
	}
	ls := lines(t, &buf)
	if ls[0]["user"] != "alice" || ls[0]["prompt_tokens"] != float64(12) {
		t.Errorf("non-secret attrs must be kept: %v", ls[0])
	}
	if ls[0]["password"] != Redacted {
		t.Errorf("password = %v, want %s", ls[0]["password"], Redacted)
	}
	if g, _ := ls[2]["req"].(map[string]any); g["token"] != Redacted || g["path"] != "/x" {
		t.Errorf("group attrs = %v", ls[2]["req"])
	}
}

// TestREQ064_SecretNameMatching pins the name rules, including near misses
// that must stay readable.
func TestREQ064_SecretNameMatching(t *testing.T) {
	for _, n := range []string{"token", "Token", "api_key", "API-KEY", "apiKey", "x-api-key",
		"password", "authorization", "cookie", "Set-Cookie", "session", "sessionID",
		"client_secret", "DATABASE_URL", "master_key", "csrf_token",
		"pwd", "auth", "jwt", "sid", "otp", "sessionid", "secretkey", "accesstoken",
		"authtoken", "privatekey", "masterkey", "apikey", "refreshtoken", "SecretKey"} {
		if !IsSecretName(n) {
			t.Errorf("%q should be secret", n)
		}
	}
	for _, n := range []string{"prompt_tokens", "tokens", "request_id", "status", "path",
		"monkey", "model", "latency_ms", "keys_total", "max_tokens", "turkey",
		"author", "authority", "keyboard"} {
		if IsSecretName(n) {
			t.Errorf("%q should not be secret", n)
		}
	}
}

// TestREQ064_SecretNamedGroupRedactsMembers pins the group behaviour: members
// of a group whose name is secret are redacted, keys stay visible.
func TestREQ064_SecretNamedGroupRedactsMembers(t *testing.T) {
	const secret = "grp-secret-777"
	var buf bytes.Buffer
	log := New(&buf, "info")
	log.Info("g", slog.Group("credentials", "user", secret, "pass", secret),
		slog.Group("req", "path", "/x"))
	log.WithGroup("secret").Info("wg", "a", secret)
	if strings.Contains(buf.String(), secret) {
		t.Fatalf("group member leaked:\n%s", buf.String())
	}
	ls := lines(t, &buf)
	if c, _ := ls[0]["credentials"].(map[string]any); c["user"] != Redacted || c["pass"] != Redacted {
		t.Errorf("credentials group = %v", ls[0]["credentials"])
	}
	if r, _ := ls[0]["req"].(map[string]any); r["path"] != "/x" {
		t.Errorf("plain group altered: %v", ls[0]["req"])
	}
}

func TestREQ064_RequestIDFromContext(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "info")
	ctx := WithRequestID(context.Background(), "rid-1")
	log.InfoContext(ctx, "hello")
	log.Info("no ctx")
	ls := lines(t, &buf)
	if ls[0]["request_id"] != "rid-1" {
		t.Errorf("request_id = %v", ls[0]["request_id"])
	}
	if _, ok := ls[1]["request_id"]; ok {
		t.Errorf("line without context must not carry a request_id: %v", ls[1])
	}
}

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	New(&buf, "warn").Info("dropped")
	if buf.Len() != 0 {
		t.Errorf("info logged at warn level: %s", buf.String())
	}
}
