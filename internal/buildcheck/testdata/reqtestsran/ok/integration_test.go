//go:build integration

package sample

import "testing"

// Behind a build tag: not run by `go test ./...`, so it must not be required.
func TestREQ099_NeedsDatabase(t *testing.T) {}
