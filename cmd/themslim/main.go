// Command themslim is the single binary of theM-slim: gateway, admin API and
// embedded UI (plan §1).
//
// main.go holds subcommand dispatch and wiring only. Each subcommand lives in
// its own file so later tasks (serve in T003/T004, admin in T008, healthcheck
// in T004) add a file and one registry entry instead of editing this one.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/aviciot/theM-slim/internal/version"
)

func main() {
	// Ctrl-C and SIGTERM cancel the command context; long-running subcommands
	// (serve) use it for graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if !errors.Is(err, errUsage) {
			fmt.Fprintf(os.Stderr, "themslim: %v\n", err)
		}
		os.Exit(1)
	}
}

// errUsage signals that usage has already been printed to stderr.
var errUsage = errors.New("usage")

// command is one subcommand of the themslim binary.
type command struct {
	name    string
	summary string
	// run receives the arguments after the subcommand name.
	run func(ctx context.Context, env *environment, args []string) error
}

// environment carries the process streams so subcommands stay testable: no
// subcommand writes to os.Stdout or os.Stderr directly.
type environment struct {
	stdout io.Writer
	stderr io.Writer
}

// commands is the dispatch table. Later tasks append their entries here.
func commands() []*command {
	return []*command{
		versionCmd(),
		serveCmd(),
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	env := &environment{stdout: stdout, stderr: stderr}
	all := commands()

	if len(args) == 0 {
		usage(stderr, all)
		return errUsage
	}

	name := args[0]
	switch name {
	case "-h", "--help", "help":
		usage(stdout, all)
		return nil
	}

	for _, c := range all {
		if c.name == name {
			return c.run(ctx, env, args[1:])
		}
	}

	fmt.Fprintf(stderr, "themslim: unknown subcommand %q\n\n", name)
	usage(stderr, all)
	return errUsage
}

func usage(w io.Writer, all []*command) {
	fmt.Fprintf(w, "themslim %s\n\nUsage:\n  themslim <command> [flags]\n\nCommands:\n", version.Info())
	for _, c := range all {
		fmt.Fprintf(w, "  %-14s %s\n", c.name, c.summary)
	}
	fmt.Fprintln(w, "\nRun 'themslim <command> -h' for the flags of a command.")
}
