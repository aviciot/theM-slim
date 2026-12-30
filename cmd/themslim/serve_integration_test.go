//go:build integration

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/aviciot/theM-slim/internal/testutil/testdb"
)

func TestMain(m *testing.M) { testdb.Main(m) }

// TestREQ061_MigrationsRunAtStartup asserts serve migrates a real database.
func TestREQ061_MigrationsRunAtStartup(t *testing.T) {
	d := testdb.New(t)
	setServeEnv(t, d.URL)
	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"serve"}, &out, &errOut); err != nil {
		t.Fatalf("serve: %v", err)
	}
	if !strings.Contains(out.String(), "migrations applied") {
		t.Errorf("stdout = %q", out.String())
	}
	var n int
	if err := d.Pool.QueryRow(context.Background(),
		"SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied").Scan(&n); err != nil || n != 1 {
		t.Fatalf("migration 1 not recorded: n=%d err=%v", n, err)
	}
}

// TestREQ061_FailedMigrationStopsStartup asserts that when a migration fails
// (here: the goose bookkeeping table is unusable) serve returns an error and
// never reports success.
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
	var out, errOut bytes.Buffer
	err := run(ctx, []string{"serve"}, &out, &errOut)
	if err == nil {
		t.Fatal("serve must fail when migrations fail")
	}
	if strings.Contains(out.String(), "migrations applied") {
		t.Errorf("serve claimed success: %q", out.String())
	}
}
