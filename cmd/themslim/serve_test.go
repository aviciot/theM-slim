package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func setServeEnv(t *testing.T, databaseURL string) {
	t.Helper()
	t.Setenv("DATABASE_URL", databaseURL)
	t.Setenv("MASTER_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
}

// TestREQ061_ServeFailsWhenDatabaseUnreachable asserts serve returns an error
// (so main exits non-zero) instead of starting when migrations cannot run.
func TestREQ061_ServeFailsWhenDatabaseUnreachable(t *testing.T) {
	// Port 1 on loopback: nothing listens there.
	setServeEnv(t, "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=2")
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"serve"}, &out, &errOut)
	if err == nil {
		t.Fatal("serve must fail when the database is unreachable")
	}
	if strings.Contains(out.String(), "migrations applied") {
		t.Errorf("serve claimed success: %q", out.String())
	}
	if strings.Contains(err.Error(), "u:p") {
		t.Errorf("error leaks credentials: %v", err)
	}
}

// TestREQ061_ServeFailsOnInvalidDatabaseURL asserts a malformed URL fails
// closed and the error does not echo the URL.
func TestREQ061_ServeFailsOnInvalidDatabaseURL(t *testing.T) {
	setServeEnv(t, "postgres://user:secretpw@host:notaport/db")
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"serve"}, &out, &errOut)
	if err == nil {
		t.Fatal("serve must fail on an invalid DATABASE_URL")
	}
	if strings.Contains(err.Error(), "secretpw") {
		t.Errorf("error leaks the password: %v", err)
	}
}
