package db

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
)

func TestMigrateConcurrentFreshDatabase(t *testing.T) {
	database := openMigrationTestDatabase(t)
	checkConcurrentMigration(t, database)
}

func TestMigrateConcurrentUpgradeFromV15(t *testing.T) {
	database := openMigrationTestDatabase(t)
	ctx := context.Background()
	if err := initializeSchemaMigrations(ctx, database); err != nil {
		t.Fatal(err)
	}
	conn, err := database.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, m := range migrations {
		if m.Version > 15 {
			break
		}
		if err := applyMigration(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
	checkConcurrentMigration(t, database)
	if _, err := database.Exec("SELECT metrics_samples,metrics_cpu,metrics_memory,metrics_disk_io,metrics_network,delete_started_at FROM vms LIMIT 0"); err != nil {
		t.Fatal(err)
	}
}

func checkConcurrentMigration(t *testing.T, database *sql.DB) {
	t.Helper()
	workers := 6
	start := make(chan struct{})
	errorsByMigration := make(chan error, workers)
	for range workers {
		go func() {
			<-start
			errorsByMigration <- Migrate(context.Background(), database)
		}()
	}
	close(start)
	for range workers {
		if err := <-errorsByMigration; err != nil {
			t.Fatalf("concurrent Migrate failed: %v", err)
		}
	}

	rows, err := database.Query(`SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var versions []int
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, version)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(versions) != len(migrations) {
		t.Fatalf("applied versions = %v, want %d migrations", versions, len(migrations))
	}
	for i, migration := range migrations {
		if versions[i] != migration.Version {
			t.Fatalf("applied version %d = %d, want %d", i, versions[i], migration.Version)
		}
	}
}

func openMigrationTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping isolated PostgreSQL migration test")
	}
	admin, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	var databaseName string
	if err := admin.QueryRow(`SELECT 'pve_manage_migration_' || replace(gen_random_uuid()::text, '-', '')`).Scan(&databaseName); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	quotedName := `"` + databaseName + `"`
	if _, err := admin.Exec(`CREATE DATABASE ` + quotedName); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	testURL, err := url.Parse(dsn)
	if err != nil {
		_, _ = admin.Exec(`DROP DATABASE ` + quotedName + ` WITH (FORCE)`)
		_ = admin.Close()
		t.Fatal(err)
	}
	testURL.Path = "/" + databaseName
	database, err := Open(testURL.String())
	if err != nil {
		_, _ = admin.Exec(`DROP DATABASE ` + quotedName + ` WITH (FORCE)`)
		_ = admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = database.Close()
		if _, err := admin.Exec(`DROP DATABASE ` + quotedName + ` WITH (FORCE)`); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		if err := admin.Close(); err != nil {
			t.Errorf("close migration test admin database: %v", err)
		}
	})
	return database
}
