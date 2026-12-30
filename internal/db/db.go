// Package db owns the PostgreSQL connection pool and the embedded schema
// migrations (plan §4, REQ-061).
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var embedded embed.FS

// Migrations returns the migrations embedded in the binary, rooted so that the
// .sql files are at the top level.
func Migrations() fs.FS {
	sub, err := fs.Sub(embedded, "migrations")
	if err != nil {
		// Unreachable: "migrations" is a constant that the embed directive
		// above guarantees to exist.
		panic(err)
	}
	return sub
}

// Open creates a pgx pool for url and checks that the database answers.
// The caller owns the pool and must Close it.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx errors can echo parts of the URL; do not include the URL itself.
		return nil, errors.New("db: not a valid PostgreSQL connection string")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}

// Migrate applies the embedded migrations (REQ-061).
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return MigrateFS(ctx, pool, Migrations())
}

// MigrateFS applies the migrations in fsys, which holds .sql files at its top
// level. Order is strict: a migration that is older than the newest applied
// one is an error, never silently applied late (plan §4). Any failure is
// returned and the caller must not start serving.
func MigrateFS(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	// Closing sqlDB does not close the pool: OpenDBFromPool leaves it open.
	defer func() { _ = sqlDB.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, fsys)
	if err != nil {
		return fmt.Errorf("db: migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("db: migrations: %w", err)
	}
	return nil
}
