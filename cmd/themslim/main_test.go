package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/aviciot/theM-slim/internal/version"
)

// TestDispatchKnownSubcommand asserts the dispatch table routes a known name
// to its command and reports success.
func TestDispatchKnownSubcommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"version"}, &out, &errOut); err != nil {
		t.Fatalf("run(version): %v", err)
	}
	if !strings.Contains(out.String(), version.Version) {
		t.Errorf("version output %q should contain %q", out.String(), version.Version)
	}
	if !strings.Contains(out.String(), "build_sha:") {
		t.Errorf("version output %q should contain build_sha", out.String())
	}
	if errOut.Len() != 0 {
		t.Errorf("stderr should be empty, got %q", errOut.String())
	}
}

// TestDispatchUnknownSubcommandFails asserts an unknown name is an error and
// prints usage rather than doing something surprising.
func TestDispatchUnknownSubcommandFails(t *testing.T) {
	var out, errOut bytes.Buffer
	err := run(context.Background(), []string{"nope"}, &out, &errOut)
	if err == nil {
		t.Fatal("expected an error for an unknown subcommand")
	}
	if !strings.Contains(errOut.String(), "unknown subcommand") {
		t.Errorf("stderr should explain the problem, got %q", errOut.String())
	}
	if !strings.Contains(errOut.String(), "Commands:") {
		t.Errorf("stderr should list the available commands, got %q", errOut.String())
	}
}

// TestDispatchNoArgsPrintsUsage asserts a bare invocation is a usage error.
func TestDispatchNoArgsPrintsUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run(context.Background(), nil, &out, &errOut); err == nil {
		t.Fatal("expected a usage error with no arguments")
	}
	if !strings.Contains(errOut.String(), "Usage:") {
		t.Errorf("stderr should contain usage, got %q", errOut.String())
	}
}

// TestDispatchHelpSucceeds asserts help is not an error and goes to stdout.
func TestDispatchHelpSucceeds(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		var out, errOut bytes.Buffer
		if err := run(context.Background(), []string{arg}, &out, &errOut); err != nil {
			t.Errorf("run(%s): %v", arg, err)
		}
		if !strings.Contains(out.String(), "Commands:") {
			t.Errorf("run(%s): stdout should list commands, got %q", arg, out.String())
		}
	}
}

// TestDispatchTableHasUniqueNames guards the extension point: later tasks add
// subcommands, and a duplicate name would silently shadow an earlier entry.
func TestDispatchTableHasUniqueNames(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range commands() {
		if c.name == "" {
			t.Error("a command has an empty name")
		}
		if c.summary == "" {
			t.Errorf("command %q has no summary", c.name)
		}
		if c.run == nil {
			t.Errorf("command %q has no run function", c.name)
		}
		if seen[c.name] {
			t.Errorf("duplicate subcommand name %q", c.name)
		}
		seen[c.name] = true
	}
}
