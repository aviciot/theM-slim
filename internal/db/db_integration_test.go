//go:build integration

package db_test

import (
	"testing"
	"testing/fstest"

	"github.com/aviciot/theM-slim/internal/db"
	"github.com/aviciot/theM-slim/internal/testutil/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMain(m *testing.M) { testdb.Main(m) }

// bare returns an unmigrated database: it clones the template and removes the
// migration bookkeeping so MigrateFS runs from scratch.
func bare(t *testing.T) *pgxpool.Pool {
	t.Helper()
	d := testdb.New(t)
	if _, err := d.Pool.Exec(t.Context(), "DROP TABLE goose_db_version"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	return d.Pool
}

func TestREQ061_MigrationsApplyAndUUIDWorks(t *testing.T) {
	pool := bare(t)
	if err := db.Migrate(t.Context(), pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	var v int64
	if err := pool.QueryRow(t.Context(), "SELECT max(version_id) FROM goose_db_version").Scan(&v); err != nil || v != 1 {
		t.Fatalf("version = %d, err = %v; want 1", v, err)
	}
	var id string
	if err := pool.QueryRow(t.Context(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil || len(id) != 36 {
		t.Fatalf("gen_random_uuid: %q %v", id, err)
	}
}

func TestREQ061_MigrateIsIdempotent(t *testing.T) {
	pool := bare(t)
	for i := range 2 {
		if err := db.Migrate(t.Context(), pool); err != nil {
			t.Fatalf("Migrate run %d: %v", i+1, err)
		}
	}
}

func TestREQ061_FailedMigrationReturnsError(t *testing.T) {
	pool := bare(t)
	fsys := fstest.MapFS{
		"00001_ok.sql":  {Data: []byte("-- +goose Up\nCREATE TABLE t1 (id int);\n")},
		"00002_bad.sql": {Data: []byte("-- +goose Up\nCREATE TABLE t2 (id int, id int);\n")},
	}
	if err := db.MigrateFS(t.Context(), pool, fsys); err == nil {
		t.Fatal("a failing migration must return an error")
	}
}

func TestREQ061_OutOfOrderMigrationIsRejected(t *testing.T) {
	pool := bare(t)
	first := fstest.MapFS{
		"00001_a.sql": {Data: []byte("-- +goose Up\nCREATE TABLE a (id int);\n")},
		"00003_c.sql": {Data: []byte("-- +goose Up\nCREATE TABLE c (id int);\n")},
	}
	if err := db.MigrateFS(t.Context(), pool, first); err != nil {
		t.Fatalf("first: %v", err)
	}
	// 00002 shows up after 00003 was applied: strict order must refuse it.
	second := fstest.MapFS{
		"00001_a.sql": first["00001_a.sql"],
		"00002_b.sql": {Data: []byte("-- +goose Up\nCREATE TABLE b (id int);\n")},
		"00003_c.sql": first["00003_c.sql"],
	}
	if err := db.MigrateFS(t.Context(), pool, second); err == nil {
		t.Fatal("an out-of-order migration must be rejected")
	}
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM pg_tables WHERE tablename = 'b'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("table b exists (n=%d, err=%v); out-of-order migration was applied", n, err)
	}
}
