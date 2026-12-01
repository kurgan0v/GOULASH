// Package storagetest gives the database tests a migrated PostgreSQL database of their own.
//
// The server comes from TEST_DATABASE_URL, a user that may create databases. A test binary
// creates one database, migrates it, shares it between its tests and drops it when they end;
// tests keep apart by using visitors and query keys of their own. Without the variable the
// tests are skipped, and in CI they fail. DATABASE_URL is never read, so tests cannot reach the
// data of a running service.
package storagetest

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"goulash/internal/config"
	"goulash/internal/storage"
)

// EnvURL names the variable with the URL of the test server.
const EnvURL = "TEST_DATABASE_URL"

var shared *storage.DB

// Run runs the tests of a package with a fresh database. A package with database tests calls it
// from TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(storagetest.Run(m)) }
func Run(m *testing.M) int {
	admin := os.Getenv(EnvURL)
	if admin == "" {
		return m.Run()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	name := fmt.Sprintf("goulash_test_%d", time.Now().UnixNano())
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "storagetest: connecting to the test server:", err)
		return 1
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = conn.Close(context.Background())
	}()
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "storagetest: creating the test database:", err)
		return 1
	}
	u, err := url.Parse(admin)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "storagetest: the URL does not parse")
		return 1
	}
	u.Path = "/" + name
	db, err := storage.Open(config.NewSecret(u.String()), 8)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "storagetest:", err)
		return 1
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "storagetest:", err)
		return 1
	}
	shared = db
	return m.Run()
}

// DB returns the database of the test binary, skipping the test when there is none.
func DB(t testing.TB) *storage.DB {
	t.Helper()
	if shared == nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is not set in CI", EnvURL)
		}
		t.Skipf("%s is not set", EnvURL)
	}
	return shared
}

// NewVisitor returns a visitor no other test uses.
func NewVisitor(t testing.TB) storage.Visitor {
	t.Helper()
	var v storage.Visitor
	_, _ = rand.Read(v[:])
	return v
}

// UniqueKey returns a query key no other test uses.
func UniqueKey(t testing.TB) string {
	t.Helper()
	return fmt.Sprintf("%s|%s", t.Name(), rand.Text())
}
