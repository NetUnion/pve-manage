package db

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/NetUnion/pve-manage/internal/testutil/pgtest"
)

func TestMigrateConcurrentFreshDatabase(t *testing.T) {
	database := openMigrationTestDatabase(t)
	checkConcurrentMigration(t, database)
}

func TestMigrateConcurrentUpgradeFromV15(t *testing.T) {
	database := openMigrationTestDatabase(t)
	migrateThrough(t, database, 15)
	checkConcurrentMigration(t, database)
	if _, err := database.Exec("SELECT metrics_samples,metrics_cpu,metrics_memory,metrics_disk_io,metrics_network,delete_started_at FROM vms LIMIT 0"); err != nil {
		t.Fatal(err)
	}
}

func migrateThrough(t *testing.T, database *sql.DB, version int) {
	t.Helper()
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
		if m.Version > version {
			break
		}
		if err := applyMigration(ctx, conn, m); err != nil {
			t.Fatal(err)
		}
	}
}
func TestClusterOverviewMigrationPreservesLegacyHistory(t *testing.T) {
	database := openMigrationTestDatabase(t)
	migrateThrough(t, database, 19)
	if _, err := database.Exec(`
		INSERT INTO node_metrics(cluster_key,node,cpu_ratio,mem_ratio,recorded_at,created_at)
		VALUES
			('lab','pve1',0,0,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z'),
			('lab','pve2',0.25,0.5,'2026-11-01T00:00:00Z','2026-11-01T00:00:00Z')
	`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(t.Context(), database); err != nil {
		t.Fatal(err)
	}
	var intact bool
	if err := database.QueryRow(`
		SELECT
			(SELECT max(version)=20 FROM schema_migrations)
			AND (SELECT count(*)=2
				AND count(*) FILTER(WHERE cpu_ratio=0 AND mem_ratio=0)=1
				AND count(*) FILTER(WHERE cpu_ratio=0.25 AND mem_ratio=0.5)=1
				FROM node_metrics)
			AND (SELECT count(*)=0 FROM cluster_node_samples)
			AND (SELECT count(*)=0 FROM cluster_storage_samples)
			AND to_regclass('cluster_overview_state') IS NOT NULL
	`).Scan(&intact); err != nil || !intact {
		t.Fatalf("v20 did not preserve and isolate legacy history: %v", err)
	}
}

func TestDuplicateAddressesRollBackMigration(t *testing.T) {
	database := openMigrationTestDatabase(t)
	migrateThrough(t, database, 18)
	if _, err := database.Exec(`INSERT INTO vms(owner_username,cluster_key,vmid,vmname,ip,password,sshkeys_json,shared_usernames_json,security_group_name,config_json,prefer_status_json,real_status_json,sync_state,created_at,updated_at)
 SELECT 'alice','a',n,'vm','10.2.3.4/' || n,'','[]','[]','','{}','{}','{}','synced','now','now' FROM generate_series(23,24) n`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(t.Context(), database); err == nil || !strings.Contains(err.Error(), "duplicate active VM addresses") {
		t.Fatalf("expected preflight failure, got %v", err)
	}
	var intact bool
	if err := database.QueryRow(`SELECT (SELECT max(version) FROM schema_migrations)=18 AND (SELECT count(*) FROM vms)=2 AND to_regprocedure('vm_ip_host(text)') IS NULL`).Scan(&intact); err != nil || !intact {
		t.Fatal("v19 partial migration", err)
	}
	if _, err := database.Exec(`UPDATE vms SET ip='10.2.3.5/24' WHERE vmid=24`); err != nil {
		t.Fatal(err)
	}
	checkConcurrentMigration(t, database)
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
	return pgtest.OpenIsolatedPostgreSQL(t, Open)
}
