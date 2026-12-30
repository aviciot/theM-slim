package db_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/aviciot/theM-slim/internal/db"
)

// TestREQ061_MigrationsAreEmbedded asserts the binary carries its migrations
// and that the baseline checks gen_random_uuid.
func TestREQ061_MigrationsAreEmbedded(t *testing.T) {
	b, err := fs.ReadFile(db.Migrations(), "00001_init.sql")
	if err != nil {
		t.Fatalf("00001_init.sql not embedded: %v", err)
	}
	if !strings.Contains(string(b), "gen_random_uuid") {
		t.Error("00001_init.sql must check that gen_random_uuid is available")
	}
}

// TestREQ061_OpenRejectsInvalidURLWithoutEchoingIt asserts bad input fails
// closed and the password does not reach the error text.
func TestREQ061_OpenRejectsInvalidURLWithoutEchoingIt(t *testing.T) {
	_, err := db.Open(t.Context(), "postgres://user:secretpw@host:notaport/db")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "secretpw") {
		t.Errorf("error leaks the password: %v", err)
	}
}
