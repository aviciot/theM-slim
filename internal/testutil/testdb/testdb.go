// Package testdb gives each test its own real PostgreSQL database.
//
// The first call in a test binary creates a template database and migrates it
// once; every test then clones the template (CREATE DATABASE ... TEMPLATE),
// which is far cheaper than re-running migrations. Run Main from TestMain so
// the template is dropped when the package finishes.
//
// Configuration: TEST_DATABASE_URL points at any database on the server under
// test (the user needs CREATEDB). When it is unset the test is skipped, unless
// REQUIRE_DB=1, in which case it fails. When it is set but unusable the test
// always fails. CI sets REQUIRE_DB so a
// missing database can never turn a green run into a silent skip.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aviciot/theM-slim/internal/db"
)

// Database is one test's private, migrated database.
type Database struct {
	Pool *pgxpool.Pool
	// URL is a connection string for this database.
	URL string
}

var (
	mu       sync.Mutex // serialises template setup and cloning
	template string     // name of the migrated template, "" until created
	baseURL  *url.URL
)

// Main runs the package's tests and drops the template database afterwards.
// Use it as: func TestMain(m *testing.M) { testdb.Main(m) }.
func Main(m *testing.M) {
	code := m.Run()
	dropTemplate()
	os.Exit(code)
}

// New returns a fresh migrated database that is dropped when the test ends.
func New(t testing.TB) *Database {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	raw := databaseURL(t)

	mu.Lock()
	defer mu.Unlock()

	if template == "" {
		if err := createTemplate(ctx, raw); err != nil {
			// The URL is set but unusable: a broken setup, never a skip.
			t.Fatalf("testdb: TEST_DATABASE_URL is set but unusable: %v", err)
		}
	}

	name := uniqueName("t")
	if err := adminExec(ctx, "CREATE DATABASE "+quote(name)+" TEMPLATE "+quote(template)); err != nil {
		t.Fatalf("testdb: clone template: %v", err)
	}
	u := withDB(name)
	pool, err := db.Open(ctx, u)
	if err != nil {
		t.Fatalf("testdb: open clone: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		dctx, dcancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer dcancel()
		if err := adminExec(dctx, "DROP DATABASE IF EXISTS "+quote(name)+" WITH (FORCE)"); err != nil {
			t.Logf("testdb: drop %s: %v", name, err)
		}
	})
	return &Database{Pool: pool, URL: u}
}

// databaseURL returns TEST_DATABASE_URL. Only an unset variable may skip the
// test (and only without REQUIRE_DB=1); a set but broken URL fails in New.
func databaseURL(t testing.TB) string {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		unavailable(t, "TEST_DATABASE_URL is not set")
	}
	return raw
}

// unavailable fails the test when REQUIRE_DB=1 and skips it otherwise.
func unavailable(t testing.TB, why string) {
	t.Helper()
	if os.Getenv("REQUIRE_DB") == "1" {
		t.Fatalf("testdb: REQUIRE_DB=1 but no usable database: %s", why)
	}
	t.Skipf("testdb: no database (%s); set TEST_DATABASE_URL, or REQUIRE_DB=1 to make this a failure", why)
}

func createTemplate(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("TEST_DATABASE_URL is not a valid URL")
	}
	baseURL = u
	name := uniqueName("tmpl")
	if err := adminExec(ctx, "CREATE DATABASE "+quote(name)); err != nil {
		return fmt.Errorf("create template database: %w", err)
	}
	pool, err := db.Open(ctx, withDB(name))
	if err != nil {
		_ = adminExec(ctx, "DROP DATABASE IF EXISTS "+quote(name)+" WITH (FORCE)")
		return err
	}
	err = db.Migrate(ctx, pool)
	// A template must have no open connections when it is cloned.
	pool.Close()
	if err != nil {
		_ = adminExec(ctx, "DROP DATABASE IF EXISTS "+quote(name)+" WITH (FORCE)")
		return fmt.Errorf("migrate template: %w", err)
	}
	template = name
	return nil
}

func dropTemplate() {
	mu.Lock()
	defer mu.Unlock()
	if template == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = adminExec(ctx, "DROP DATABASE IF EXISTS "+quote(template)+" WITH (FORCE)")
	template = ""
}

// adminExec runs one statement on the server's maintenance database.
func adminExec(ctx context.Context, sql string) error {
	conn, err := pgx.Connect(ctx, baseURL.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

func withDB(name string) string {
	c := *baseURL
	c.Path = "/" + name
	c.RawPath = ""
	return c.String()
}

func quote(ident string) string { return pgx.Identifier{ident}.Sanitize() }

// uniqueName is unique per process and call, so packages that run in parallel
// against one server never collide.
func uniqueName(kind string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("themslim_%s_%d_%s", kind, os.Getpid(), hex.EncodeToString(b[:]))
}
