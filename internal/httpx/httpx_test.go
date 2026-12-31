package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aviciot/theM-slim/internal/logx"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

const testSHA = "0123456789abcdef0123456789abcdef01234567"

func newServer(t *testing.T, db Pinger) (*Server, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	s := New(Options{
		Logger:   logx.New(&buf, "debug"),
		DB:       db,
		Version:  "v9.9.9",
		BuildSHA: testSHA,
	})
	return s, &buf
}

func get(h http.Handler, path string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body is not JSON: %q: %v", rec.Body.String(), err)
	}
	return m
}

// TestREQ062_HealthzReturnsBuildSHA asserts /healthz reports alive plus the
// build SHA, and /version reports version plus the same SHA.
func TestREQ062_HealthzReturnsBuildSHA(t *testing.T) {
	s, _ := newServer(t, fakeDB{})
	h := s.Handler()

	rec := get(h, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz status = %d", rec.Code)
	}
	if m := decode(t, rec); m["status"] != "ok" || m["build_sha"] != testSHA {
		t.Errorf("/healthz body = %v", m)
	}

	rec = get(h, "/version")
	if rec.Code != http.StatusOK {
		t.Fatalf("/version status = %d", rec.Code)
	}
	if m := decode(t, rec); m["version"] != "v9.9.9" || m["build_sha"] != testSHA {
		t.Errorf("/version body = %v", m)
	}
}

// TestREQ062_ReadyzFailsWhenDBDown asserts /readyz is 200 with a reachable
// database and 503 without, while /healthz stays 200 and the driver error text
// never reaches the response.
func TestREQ062_ReadyzFailsWhenDBDown(t *testing.T) {
	up, _ := newServer(t, fakeDB{})
	if rec := get(up.Handler(), "/readyz"); rec.Code != http.StatusOK {
		t.Fatalf("/readyz with DB up = %d, want 200", rec.Code)
	}

	down, logs := newServer(t, fakeDB{err: errors.New("dial tcp 10.1.2.3:5432: connection refused (user=app)")})
	h := down.Handler()
	rec := get(h, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz with DB down = %d, want 503", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "10.1.2.3") || strings.Contains(rec.Body.String(), "refused") {
		t.Errorf("driver error leaked in body: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "readiness check failed") {
		t.Errorf("cause not logged: %s", logs.String())
	}
	if rec := get(h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz must stay 200 when the DB is down, got %d", rec.Code)
	}
}

// TestREQ062_NoAuthNoSecrets asserts the probe endpoints answer without any
// credentials and expose no cookie and no secret-looking field.
func TestREQ062_NoAuthNoSecrets(t *testing.T) {
	s, _ := newServer(t, fakeDB{})
	h := s.Handler()
	for _, p := range []string{"/healthz", "/readyz", "/version"} {
		rec := get(h, p) // no Authorization, no cookie
		if rec.Code != http.StatusOK {
			t.Errorf("%s without credentials = %d, want 200", p, rec.Code)
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s sets a cookie", p)
		}
		for k := range decode(t, rec) {
			if logx.IsSecretName(k) {
				t.Errorf("%s exposes secret-named field %q", p, k)
			}
		}
	}
	// A bogus credential must not change the outcome either.
	if rec := get(h, "/healthz", "Authorization", "Bearer nope"); rec.Code != http.StatusOK {
		t.Errorf("/healthz with a bad token = %d, want 200", rec.Code)
	}
	// Other methods are not served.
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz = %d, want 405", rec.Code)
	}
}

// TestREQ064_LogsAreJSONWithRequestID asserts every log line of a request,
// including the access line and a panic line, is JSON and carries the same
// request_id as the X-Request-ID response header.
func TestREQ064_LogsAreJSONWithRequestID(t *testing.T) {
	s, buf := newServer(t, fakeDB{err: errors.New("down")})
	s.Mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("kaboom secret-ish") })
	h := s.Handler()

	for _, p := range []string{"/version", "/readyz", "/boom"} {
		buf.Reset()
		// A forged inbound ID must be ignored.
		rec := get(h, p+"?token=abc123", RequestIDHeader, "forged\nid")
		id := rec.Header().Get(RequestIDHeader)
		if len(id) != 32 || id == "forged\nid" {
			t.Fatalf("%s: response request id = %q", p, id)
		}
		raw := strings.TrimSpace(buf.String())
		if raw == "" {
			t.Fatalf("%s: nothing logged", p)
		}
		for _, line := range strings.Split(raw, "\n") {
			var m map[string]any
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				t.Fatalf("%s: log line is not JSON: %q", p, line)
			}
			if m["request_id"] != id {
				t.Errorf("%s: request_id = %v, want %s in %s", p, m["request_id"], id, line)
			}
		}
		if strings.Contains(raw, "abc123") {
			t.Errorf("%s: query string leaked into the log: %s", p, raw)
		}
		if strings.Contains(raw, "kaboom") {
			t.Errorf("%s: panic value leaked into the log: %s", p, raw)
		}
	}
}

// TestREQ064_PanicAfterWriteDoesNotAppendErrorBody asserts a panic after the
// handler started the response is logged with its request_id but does not get
// the JSON error body appended.
func TestREQ064_PanicAfterWriteDoesNotAppendErrorBody(t *testing.T) {
	s, buf := newServer(t, fakeDB{})
	s.Mux.HandleFunc("GET /half", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("x")
	})
	rec := get(s.Handler(), "/half")
	if strings.Contains(rec.Body.String(), "internal_error") {
		t.Errorf("error body appended to a started response: %q", rec.Body.String())
	}
	if rec.Body.String() != "partial" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "partial")
	}
	id := rec.Header().Get(RequestIDHeader)
	var found bool
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		if m["msg"] == "panic in handler" && m["request_id"] == id {
			found = true
		}
	}
	if !found {
		t.Errorf("panic not logged with request_id %s: %s", id, buf.String())
	}
}

// TestStatusRecorderIgnoresInformational asserts a 1xx code is not taken as
// the final status.
func TestStatusRecorderIgnoresInformational(t *testing.T) {
	rec := &statusRecorder{ResponseWriter: httptest.NewRecorder()}
	rec.WriteHeader(http.StatusEarlyHints)
	if rec.status != 0 || rec.headersWritten() {
		t.Fatalf("1xx recorded as final: status=%d", rec.status)
	}
	rec.WriteHeader(http.StatusTeapot)
	if rec.status != http.StatusTeapot {
		t.Errorf("status = %d", rec.status)
	}
}

func TestRecoverReturnsGeneric500(t *testing.T) {
	s, _ := newServer(t, fakeDB{})
	s.Mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("x") })
	rec := get(s.Handler(), "/boom")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if m := decode(t, rec); m["error"] != "internal_error" {
		t.Errorf("body = %v", m)
	}
}
