// Package storage keeps searches, found suppliers, the shortlists of visitors and the counters of
// the rate limits in PostgreSQL.
package storage

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"goulash/internal/config"
)

// ErrNotFound is a search or supplier that does not exist.
var ErrNotFound = errors.New("storage: not found")

// ErrInvalidURL means the database URL cannot be used. It carries no details on purpose: the
// driver's parse errors quote the URL, which contains the password.
var ErrInvalidURL = errors.New("invalid database URL, want postgres://user:password@host:port/database")

// session limits every connection, so that no failure turns into an endless wait.
var session = map[string]string{
	"application_name":                    "goulash",
	"lock_timeout":                        "3s",
	"statement_timeout":                   "10s",
	"idle_in_transaction_session_timeout": "30s",
}

//go:embed migrations/*.sql
var embedded embed.FS

// DB is the connection pool. It is safe for concurrent use.
type DB struct {
	pool *pgxpool.Pool
}

// Open creates a pool of at most poolSize connections. It does not connect; the first use does.
// The caller must call Close.
func Open(databaseURL config.Secret, poolSize int32) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL.Reveal())
	if err != nil {
		return nil, ErrInvalidURL
	}
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	for k, v := range session {
		cfg.ConnConfig.RuntimeParams[k] = v
	}
	cfg.MaxConns = poolSize
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("creating the database pool: %w", err)
	}
	return &DB{pool: pool}, nil
}

// Close closes all connections.
func (db *DB) Close() { db.pool.Close() }

// Ping checks that the database answers within the deadline of ctx.
func (db *DB) Ping(ctx context.Context) error {
	if err := db.pool.Ping(ctx); err != nil {
		return fmt.Errorf("database ping: %w", err)
	}
	return nil
}

// Migrate applies the pending migrations. The service runs as one instance, so starts do not
// race each other for the schema.
func (db *DB) Migrate(ctx context.Context) error {
	files, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return fmt.Errorf("reading the migrations: %w", err)
	}
	sqlDB := stdlib.OpenDBFromPool(db.pool)
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, files, goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return fmt.Errorf("loading the migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("migrating the database: %w", err)
	}
	return nil
}
