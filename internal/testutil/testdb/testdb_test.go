package testdb

import "testing"

// attempt runs f and swallows the panic the recorder uses to end the "test".
func attempt(f func()) {
	defer func() { _ = recover() }()
	f()
}

// TestREQ061_MissingDatabaseSkipsWithoutRequireDB asserts an unset
// TEST_DATABASE_URL is a skip by default.
func TestREQ061_MissingDatabaseSkipsWithoutRequireDB(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "")
	t.Setenv("REQUIRE_DB", "")
	ft := &recorder{}
	attempt(func() { databaseURL(ft) })
	if !ft.skipped || ft.failed {
		t.Errorf("without REQUIRE_DB: skipped=%v failed=%v; want skip only", ft.skipped, ft.failed)
	}
}

// TestREQ061_MissingDatabaseFailsWithRequireDB asserts REQUIRE_DB=1 turns the
// missing database into a failure.
func TestREQ061_MissingDatabaseFailsWithRequireDB(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "")
	t.Setenv("REQUIRE_DB", "1")
	ft := &recorder{}
	attempt(func() { databaseURL(ft) })
	if !ft.failed || ft.skipped {
		t.Errorf("with REQUIRE_DB=1: skipped=%v failed=%v; want failure only", ft.skipped, ft.failed)
	}
}

// TestREQ061_UnusableDatabaseFailsEvenWithoutRequireDB asserts a set but
// unreachable TEST_DATABASE_URL is a failure, never a skip.
func TestREQ061_UnusableDatabaseFailsEvenWithoutRequireDB(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=2")
	t.Setenv("REQUIRE_DB", "")
	ft := &recorder{}
	attempt(func() { New(ft) })
	if !ft.failed || ft.skipped {
		t.Errorf("unusable URL: skipped=%v failed=%v; want failure only", ft.skipped, ft.failed)
	}
}

// recorder is a testing.TB that records Skip/Fatal instead of ending the test.
type recorder struct {
	testing.TB
	skipped, failed bool
}

func (r *recorder) Helper()               {}
func (r *recorder) Fatalf(string, ...any) { r.failed = true; panic("fatal") }
func (r *recorder) Skipf(string, ...any)  { r.skipped = true; panic("skip") }
