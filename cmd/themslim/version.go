package main

import (
	"context"
	"flag"
	"fmt"

	"github.com/aviciot/theM-slim/internal/version"
)

// versionCmd prints the build version and SHA injected via -ldflags.
// It needs no configuration, so it works before MASTER_KEY or a database exist.
func versionCmd() *command {
	return &command{
		name:    "version",
		summary: "print the version and build SHA",
		run: func(_ context.Context, env *environment, args []string) error {
			fs := flag.NewFlagSet("version", flag.ContinueOnError)
			fs.SetOutput(env.stderr)
			if err := fs.Parse(args); err != nil {
				return errUsage
			}
			fmt.Fprintf(env.stdout, "themslim %s\nversion: %s\nbuild_sha: %s\n",
				version.Info(), version.Version, version.BuildSHA)
			return nil
		},
	}
}
