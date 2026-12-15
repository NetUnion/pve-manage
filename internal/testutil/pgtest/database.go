package pgtest

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
)

// OpenIsolatedPostgreSQL creates a disposable database on the server selected by
// TEST_DATABASE_URL. Tests skip when no local PostgreSQL server is configured.
func OpenIsolatedPostgreSQL(tb testing.TB, open func(string) (*sql.DB, error)) *sql.DB {
	tb.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		tb.Skip("TEST_DATABASE_URL not set, skipping isolated PostgreSQL test")
	}
	testURL, err := validateDSN(dsn, os.Getenv("PVE_TEST_ISOLATED"))
	if err != nil {
		tb.Fatal(err)
	}
	admin, err := open(dsn)
	if err != nil {
		tb.Fatal(err)
	}
	ctx := context.Background()
	var isolated bool
	if err := admin.QueryRowContext(ctx, `SELECT current_database()='pve_manage_test_admin' AND current_setting('server_version_num')::int/10000=16`).Scan(&isolated); err != nil || !isolated {
		admin.Close()
		tb.Fatalf("dedicated local PostgreSQL 16 test database required: %v", err)
	}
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
	testURL.Path = "/" + databaseName
	database, err := open(testURL.String())
	if err != nil {
		_, _ = admin.ExecContext(ctx, `DROP DATABASE `+quotedName+` WITH (FORCE)`)
		_ = admin.Close()
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		_ = database.Close()
		if _, err := admin.ExecContext(context.Background(), `DROP DATABASE `+quotedName+` WITH (FORCE)`); err != nil {
			tb.Errorf("drop isolated database: %v", err)
		}
		_ = admin.Close()
	})
	return database
}

func validateDSN(dsn, confirmation string) (*url.URL, error) {
	u, err := url.Parse(dsn)
	if confirmation != "1" || err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		(u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || u.Port() == "" || u.Path != "/pve_manage_test_admin" ||
		u.RawPath != "" || u.Fragment != "" || (u.RawQuery != "" && u.RawQuery != "sslmode=disable") {
		return nil, fmt.Errorf("set PVE_TEST_ISOLATED=1 and use a dedicated loopback PostgreSQL 16 instance with explicit port and database pve_manage_test_admin")
	}
	return u, nil
}
