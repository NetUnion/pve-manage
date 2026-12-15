package testutil

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	dbstore "github.com/NetUnion/pve-manage/internal/db"
)

// OpenIsolatedPostgreSQL creates a disposable database on the server selected by
// TEST_DATABASE_URL. Tests skip when no local PostgreSQL server is configured.
func OpenIsolatedPostgreSQL(tb testing.TB) *sql.DB {
	tb.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		tb.Skip("TEST_DATABASE_URL not set, skipping isolated PostgreSQL test")
	}
	admin, err := dbstore.Open(dsn)
	if err != nil {
		tb.Fatal(err)
	}
	ctx := context.Background()
	var databaseName string
	if err := admin.QueryRowContext(ctx, `SELECT 'pve_manage_test_' || replace(gen_random_uuid()::text, '-', '')`).Scan(&databaseName); err != nil {
		_ = admin.Close()
		tb.Fatal(err)
	}
	quotedName := `"` + databaseName + `"`
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE `+quotedName); err != nil {
		_ = admin.Close()
		tb.Fatal(err)
	}
	testURL, err := url.Parse(dsn)
	if err != nil {
		_, _ = admin.ExecContext(ctx, `DROP DATABASE `+quotedName+` WITH (FORCE)`)
		_ = admin.Close()
		tb.Fatal(err)
	}
	testURL.Path = "/" + databaseName
	database, err := dbstore.Open(testURL.String())
	if err != nil {
		_, _ = admin.ExecContext(ctx, `DROP DATABASE `+quotedName+` WITH (FORCE)`)
		_ = admin.Close()
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		_ = database.Close()
		_, _ = admin.ExecContext(context.Background(), `DROP DATABASE `+quotedName+` WITH (FORCE)`)
		_ = admin.Close()
	})
	migrateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := dbstore.Migrate(migrateCtx, database); err != nil {
		tb.Fatal(err)
	}
	return database
}
