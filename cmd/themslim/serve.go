package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/aviciot/theM-slim/internal/config"
	"github.com/aviciot/theM-slim/internal/db"
	"github.com/aviciot/theM-slim/internal/httpx"
	"github.com/aviciot/theM-slim/internal/logx"
	"github.com/aviciot/theM-slim/internal/version"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 30 * time.Second
)

// serveCmd loads configuration, connects to PostgreSQL, applies the embedded
// migrations and then serves HTTP until ctx is cancelled (SIGINT/SIGTERM).
// Any startup failure is returned, so main exits non-zero and the service never
// starts on a half-migrated schema (REQ-061).
func serveCmd() *command {
	return &command{
		name:    "serve",
		summary: "run migrations, then serve HTTP",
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

			logger := logx.New(env.stderr, cfg.LogLevel)
			srv := httpx.New(httpx.Options{
				Logger:   logger,
				DB:       pool,
				Version:  version.Version,
				BuildSHA: version.BuildSHA,
			})

			ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.ListenAddr)
			if err != nil {
				return fmt.Errorf("listen: %w", err)
			}
			fmt.Fprintf(env.stdout, "listening on %s\n", ln.Addr())
			return serveUntilDone(ctx, logger, ln, srv.Handler())
		},
	}
}

// serveUntilDone serves h on ln until ctx is cancelled, then stops accepting
// connections and waits up to shutdownTimeout for in-flight requests.
// WriteTimeout is deliberately 0: streams last up to 10 minutes (plan §8);
// handlers set per-request deadlines.
func serveUntilDone(ctx context.Context, logger *slog.Logger, ln net.Listener, h http.Handler) error {
	hs := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()

	select {
	case err := <-errc:
		// Serve only returns on failure here: Shutdown has not been called.
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.InfoContext(context.Background(), "shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := hs.Shutdown(sctx); err != nil {
		_ = hs.Close()
		logger.ErrorContext(context.Background(), "graceful shutdown incomplete", "error", err.Error())
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.InfoContext(context.Background(), "stopped")
	return nil
}
