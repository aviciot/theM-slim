// Package buildcheck holds repository-hygiene checks that belong to the build
// itself rather than to any runtime package (REQ-070): the .gitignore rules
// that keep secrets out of git, and the Makefile targets CI depends on.
//
// It has no runtime code; everything lives in the test file. The package
// exists so these checks run as ordinary `go test ./...` tests.
package buildcheck
