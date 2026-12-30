//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aviciot/theM-slim/internal/testutil/testdb"
)

func TestMain(m *testing.M) { testdb.Main(m) }

// syncBuffer is a bytes.Buffer safe for one writer goroutine and a polling reader.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func getJSON(t *testing.T, url string) (int, map[string]string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var m map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("GET %s: body is not JSON: %v", url, err)
	}
	return resp.StatusCode, m
}

// startServe runs `serve` on an ephemeral port and returns its base URL, a stop
// function that cancels it and returns its error, and the stdout buffer.
func startServe(t *testing.T, databaseURL string) (base string, stop func() error, stdout *syncBuffer) {
	t.Helper()
	setServeEnv(t, databaseURL)
	t.Setenv("LISTEN_ADDR", "127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	stdout = &syncBuffer{}
	var errOut syncBuffer
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, stdout, &errOut) }()

	deadline := time.Now().Add(20 * time.Second)
	for {
		if out := stdout.String(); strings.Contains(out, "listening on ") {
			addr := strings.TrimSpace(out[strings.Index(out, "listening on ")+len("listening on "):])
			base = "http://" + addr
			break
		}
		select {
		case err := <-done:
			cancel()
			t.Fatalf("serve exited before listening: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("serve did not start listening")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return base, func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(15 * time.Second):
			t.Fatal("serve did not stop after cancel")
			return nil
		}
	}, stdout
}

// TestREQ061_MigrationsRunAtStartup asserts serve migrates a real database and
// then serves HTTP until it is told to stop.
func TestREQ061_MigrationsRunAtStartup(t *testing.T) {
	d := testdb.New(t)
	base, stop, out := startServe(t, d.URL)
	if !strings.Contains(out.String(), "migrations applied") {
		t.Errorf("stdout = %q", out.String())
	}
	var n int
	if err := d.Pool.QueryRow(context.Background(),
		"SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied").Scan(&n); err != nil || n != 1 {
		t.Fatalf("migration 1 not recorded: n=%d err=%v", n, err)
	}
	if code, _ := getJSON(t, base+"/healthz"); code != http.StatusOK {
		t.Errorf("/healthz = %d", code)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve returned an error on graceful stop: %v", err)
	}
}

// TestREQ062_ServeReadyzWithRealDatabase asserts the real server reports ready
// against a live database and the `healthcheck` subcommand agrees.
func TestREQ062_ServeReadyzWithRealDatabase(t *testing.T) {
	d := testdb.New(t)
	base, stop, _ := startServe(t, d.URL)
	defer func() { _ = stop() }()

	if code, m := getJSON(t, base+"/readyz"); code != http.StatusOK || m["status"] != "ready" {
		t.Fatalf("/readyz = %d %v", code, m)
	}
	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"healthcheck", "-addr", strings.TrimPrefix(base, "http://")}, &out, &errOut); err != nil {
		t.Errorf("healthcheck: %v", err)
	}
}

// TestREQ061_FailedMigrationStopsStartup asserts that when a migration fails
// (here: the goose bookkeeping table is unusable) serve returns an error and
// never reports success or listens.
func TestREQ061_FailedMigrationStopsStartup(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if _, err := d.Pool.Exec(ctx, "DROP TABLE goose_db_version"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(ctx, "CREATE TABLE goose_db_version (unrelated int)"); err != nil {
		t.Fatal(err)
	}
	setServeEnv(t, d.URL)
	t.Setenv("LISTEN_ADDR", "127.0.0.1:0")
	var out, errOut bytes.Buffer
	err := run(ctx, []string{"serve"}, &out, &errOut)
	if err == nil {
		t.Fatal("serve must fail when migrations fail")
	}
	if strings.Contains(out.String(), "migrations applied") || strings.Contains(out.String(), "listening") {
		t.Errorf("serve claimed success: %q", out.String())
	}
}
