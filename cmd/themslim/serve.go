package main

import (
	"context"
	"flag"
	"fmt"

	"github.com/aviciot/theM-slim/internal/config"
	"github.com/aviciot/theM-slim/internal/db"
)

// serveCmd loads configuration, connects to PostgreSQL and applies the
// embedded migrations. Any failure is returned, so main exits non-zero and the
// service never starts on a half-migrated schema (REQ-061). The HTTP listener
// is added by T004; until then serve stops after the migrations.
func serveCmd() *command {
	return &command{
		name:    "serve",
		summary: "run migrations, then serve",
		run: func(ctx context.Context, env *environment, args []string) error {
			fs := flag.NewFlagSet("serve", flag.ContinueOnError)
			fs.SetOutput(env.stderr)
			if err := fs.Parse(args); err != nil {
				return errUsage
			}
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			pool, err := db.Open(ctx, cfg.DatabaseURL)
			if err != nil {
				return err
			}
			defer pool.Close()
			if err := db.Migrate(ctx, pool); err != nil {
				return err
			}
			fmt.Fprintln(env.stdout, "migrations applied")
			return nil
		},
	}
}
