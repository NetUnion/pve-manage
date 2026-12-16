package db

import (
	"context"
	"database/sql"
	"fmt"
)

const migrationLockKey int64 = 0x7076656d69677261

type Migration struct {
	Version int
	Name    string
	SQL     string
}

var migrations = []Migration{
	{
		Version: 1,
		Name:    "initial_schema",
		SQL: `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    email TEXT,
    name TEXT,
    groups_json TEXT NOT NULL,
    is_active INTEGER NOT NULL DEFAULT 1,
    is_admin INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    last_login_at TEXT
);

CREATE TABLE IF NOT EXISTS security_groups (
    id BIGSERIAL PRIMARY KEY,
    owner_username TEXT NOT NULL,
    name TEXT NOT NULL,
    rules_json TEXT NOT NULL,
    policy_in TEXT NOT NULL DEFAULT 'ACCEPT',
    policy_out TEXT NOT NULL DEFAULT 'ACCEPT',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(owner_username, name)
);

CREATE TABLE IF NOT EXISTS templates (
    id BIGSERIAL PRIMARY KEY,
    cluster_key TEXT NOT NULL,
    template_vmid INTEGER NOT NULL,
    name TEXT NOT NULL,
    description TEXT,
    os_type TEXT,
    real_status_json TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(cluster_key, template_vmid)
);

CREATE TABLE IF NOT EXISTS vms (
    id BIGSERIAL PRIMARY KEY,
    owner_username TEXT NOT NULL,
    cluster_key TEXT NOT NULL,
    vmid INTEGER NOT NULL,
    vmname TEXT NOT NULL,
    ip TEXT NOT NULL,
    password TEXT NOT NULL,
    sshkeys_json TEXT NOT NULL,
    shared_usernames_json TEXT NOT NULL,
    security_group_name TEXT NOT NULL,
    uestc_restricted INTEGER NOT NULL DEFAULT 0,
    config_json TEXT NOT NULL,
    prefer_status_json TEXT NOT NULL,
    real_status_json TEXT NOT NULL,
    sync_state TEXT NOT NULL,
    sync_error TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT,
    delete_requested_at TEXT,
    delete_execute_after TEXT,
    UNIQUE(cluster_key, vmid)
);
`,
	},
	{
		Version: 2,
		Name:    "managed_vm_flag",
		SQL: `
ALTER TABLE vms ADD COLUMN managed INTEGER NOT NULL DEFAULT 1;
`,
	},
	{
		Version: 3,
		Name:    "active_vm_unique_index",
		SQL: `
CREATE TABLE vms_new (
    id BIGSERIAL PRIMARY KEY,
    owner_username TEXT NOT NULL,
    cluster_key TEXT NOT NULL,
    vmid INTEGER NOT NULL,
    vmname TEXT NOT NULL,
    ip TEXT NOT NULL,
    password TEXT NOT NULL,
    sshkeys_json TEXT NOT NULL,
    shared_usernames_json TEXT NOT NULL,
    security_group_name TEXT NOT NULL,
    uestc_restricted INTEGER NOT NULL DEFAULT 0,
    config_json TEXT NOT NULL,
    prefer_status_json TEXT NOT NULL,
    real_status_json TEXT NOT NULL,
    sync_state TEXT NOT NULL,
    sync_error TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT,
    delete_requested_at TEXT,
    delete_execute_after TEXT,
    managed INTEGER NOT NULL DEFAULT 1
);

INSERT INTO vms_new(
    id, owner_username, cluster_key, vmid, vmname, ip, password,
    sshkeys_json, shared_usernames_json, security_group_name, uestc_restricted,
    config_json, prefer_status_json, real_status_json, sync_state, sync_error,
    version, created_at, updated_at, deleted_at, delete_requested_at, delete_execute_after, managed
)
SELECT
    id, owner_username, cluster_key, vmid, vmname, ip, password,
    sshkeys_json, shared_usernames_json, security_group_name, uestc_restricted,
    config_json, prefer_status_json, real_status_json, sync_state, sync_error,
    version, created_at, updated_at, deleted_at, delete_requested_at, delete_execute_after, managed
FROM vms;

DROP TABLE vms;
ALTER TABLE vms_new RENAME TO vms;
CREATE UNIQUE INDEX IF NOT EXISTS idx_vms_active_cluster_vmid
    ON vms(cluster_key, vmid)
    WHERE deleted_at IS NULL;
`,
	},
	{
		Version: 4,
		Name:    "ssh_keys_table",
		SQL: `
CREATE TABLE IF NOT EXISTS ssh_keys (
    id BIGSERIAL PRIMARY KEY,
    owner_username TEXT NOT NULL,
    name TEXT NOT NULL,
    public_key TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(owner_username, name),
    UNIQUE(owner_username, public_key)
);
`,
	},
	{
		Version: 5,
		Name:    "node_column_and_metrics",
		SQL: `
ALTER TABLE vms ADD COLUMN node TEXT;

CREATE TABLE IF NOT EXISTS node_metrics (
    id BIGSERIAL PRIMARY KEY,
    cluster_key TEXT NOT NULL,
    node TEXT NOT NULL,
    cpu_ratio REAL NOT NULL,
    mem_ratio REAL NOT NULL,
    recorded_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE(cluster_key, node, recorded_at)
);

CREATE INDEX IF NOT EXISTS idx_node_metrics_cluster_node_recorded
    ON node_metrics(cluster_key, node, recorded_at);
`,
	},
	{
		Version: 6,
		Name:    "security_group_policy_columns",
		SQL: `
-- policy_in/policy_out were already present in the initial schema.
-- Keep this migration as a no-op so fresh databases and older installs
-- can both advance schema_migrations without trying to add duplicate columns.
SELECT 1;
`,
	},
	{
		Version: 7,
		Name:    "vm_tasks_table",
		SQL: `
CREATE TABLE IF NOT EXISTS vm_tasks (
    id BIGSERIAL PRIMARY KEY,
    vm_id INTEGER NOT NULL,
    seq INTEGER NOT NULL,
    kind TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    status TEXT NOT NULL,
    error TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    started_at TEXT,
    finished_at TEXT,
    UNIQUE(vm_id, seq)
);

CREATE INDEX IF NOT EXISTS idx_vm_tasks_vm_status_seq
    ON vm_tasks(vm_id, status, seq, id);
`,
	},
	{
		Version: 8,
		Name:    "maintenance_tasks_table",
		SQL: `
CREATE TABLE IF NOT EXISTS maintenance_tasks (
    id BIGSERIAL PRIMARY KEY,
    kind TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    status TEXT NOT NULL,
    error TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    started_at TEXT,
    finished_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_maintenance_tasks_kind_status_created
    ON maintenance_tasks(kind, status, created_at, id);
`,
	},
	{
		Version: 9,
		Name:    "vm_task_queue_paused",
		SQL: `
ALTER TABLE vms ADD COLUMN task_queue_paused INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		Version: 10,
		Name:    "vm_target_node",
		SQL: `
ALTER TABLE vms ADD COLUMN target_node TEXT;
`,
	},
	{
		Version: 11,
		Name:    "vm_metrics_json",
		SQL: `
ALTER TABLE vms ADD COLUMN metrics_json TEXT NOT NULL DEFAULT '[]';
`,
	},
	{
		Version: 12,
		Name:    "normalize_managed_vm_names",
		SQL: `
UPDATE vms
SET vmname = substr(vmname, length(owner_username) + 2)
WHERE managed = 1
  AND vmname LIKE owner_username || '-%';
`,
	},
	{
		Version: 13,
		Name:    "backfill_target_node",
		SQL: `
UPDATE vms
SET target_node = COALESCE(NULLIF(TRIM(target_node), ''), NULLIF(TRIM(node), ''))
WHERE target_node IS NULL OR TRIM(target_node) = '';
`,
	},
	{
		Version: 14,
		Name:    "vm_quota_exempt",
		SQL: `
ALTER TABLE vms ADD COLUMN quota_exempt INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		Version: 15,
		Name:    "vm_task_attempt_count",
		SQL: `
ALTER TABLE vm_tasks ADD COLUMN attempt_count INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		Version: 16,
		Name:    "vm_metrics_summary",
		SQL: `
ALTER TABLE vms
    ADD COLUMN metrics_samples INTEGER,
    ADD COLUMN metrics_cpu DOUBLE PRECISION,
    ADD COLUMN metrics_memory DOUBLE PRECISION,
    ADD COLUMN metrics_disk_io DOUBLE PRECISION,
    ADD COLUMN metrics_network DOUBLE PRECISION;
`,
	},
	{
		Version: 17,
		Name:    "irreversible_vm_deletion",
		SQL:     "ALTER TABLE vms ADD COLUMN delete_started_at TEXT;",
	},
	{
		Version: 18, Name: "vm_request_keys", SQL: `
 CREATE TABLE vm_request_keys(
   username TEXT NOT NULL, request_key TEXT NOT NULL,
   created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
   PRIMARY KEY(username, request_key)
 );
 CREATE INDEX vm_request_keys_created_at ON vm_request_keys(created_at);`,
	},
	{
		Version: 19, Name: "active_vm_address", SQL: `
-- PVE discovery can return non-address values such as dhcp.
CREATE FUNCTION vm_ip_host(value text) RETURNS text
LANGUAGE plpgsql IMMUTABLE STRICT AS $$
BEGIN
 RETURN host(btrim(value)::inet);
EXCEPTION WHEN invalid_text_representation THEN RETURN NULL;
END $$;
DO $$
BEGIN
 IF EXISTS (SELECT FROM vms WHERE deleted_at IS NULL AND vm_ip_host(ip) IS NOT NULL
            GROUP BY cluster_key, vm_ip_host(ip) HAVING count(*)>1) THEN
  RAISE EXCEPTION 'duplicate active VM addresses; reconcile cluster IPs before migration v19';
 END IF;
END $$;
CREATE UNIQUE INDEX vms_active_cluster_host ON vms(cluster_key,vm_ip_host(ip)) WHERE deleted_at IS NULL;
`,
	},
	{
		Version: 20, Name: "cluster_overview_samples", SQL: `
-- Keep the legacy node_metrics table untouched: its zero-filled rows came
-- from parsing the nested node status response as flat fields.
CREATE TABLE cluster_node_samples (
    cluster_key TEXT NOT NULL,
    node TEXT NOT NULL,
    status TEXT NOT NULL,
    cpu_model TEXT,
    cpus INTEGER,
    cpu_ratio DOUBLE PRECISION,
    mem_used BIGINT,
    mem_total BIGINT,
    recorded_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (cluster_key, node, recorded_at),
    CHECK (cpu_ratio IS NULL OR (cpu_ratio >= 0 AND cpu_ratio <= 1)),
    CHECK (cpus IS NULL OR cpus >= 0),
    CHECK (mem_used IS NULL OR mem_used >= 0),
    CHECK (mem_total IS NULL OR mem_total >= 0)
);
CREATE INDEX cluster_node_samples_recorded_at ON cluster_node_samples(recorded_at);

CREATE TABLE cluster_node_vm_counts (
    cluster_key TEXT NOT NULL,
    node TEXT NOT NULL,
    vm_count INTEGER NOT NULL CHECK (vm_count >= 0),
    recorded_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (cluster_key, node)
);

CREATE TABLE cluster_storage_samples (
    cluster_key TEXT NOT NULL,
    storage_key TEXT NOT NULL,
    identity_node TEXT NOT NULL DEFAULT '',
    storage_type TEXT NOT NULL DEFAULT '',
    shared BOOLEAN NOT NULL,
    nodes_json TEXT NOT NULL DEFAULT '[]',
    available_nodes_json TEXT NOT NULL DEFAULT '[]',
    used BIGINT,
    total BIGINT,
    recorded_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (cluster_key, storage_key, identity_node, recorded_at),
    CHECK (used IS NULL OR used >= 0),
    CHECK (total IS NULL OR total >= 0)
);
CREATE INDEX cluster_storage_samples_recorded_at ON cluster_storage_samples(recorded_at);

CREATE TABLE cluster_overview_state (
    cluster_key TEXT PRIMARY KEY,
    nodes_at TIMESTAMPTZ,
    storage_at TIMESTAMPTZ,
    vms_at TIMESTAMPTZ
);
`,
	},
}

func Migrate(ctx context.Context, db *sql.DB) error {
	if err := initializeSchemaMigrations(ctx, db); err != nil {
		return err
	}

	for _, migration := range migrations {
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		if err := applyMigration(ctx, conn, migration); err != nil {
			_ = conn.Close()
			return err
		}
		if err := conn.Close(); err != nil {
			return err
		}
	}

	return nil
}

func initializeSchemaMigrations(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockKey); err != nil {
		return fmt.Errorf("lock migration initialization: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`); err != nil {
		return err
	}
	return tx.Commit()
}

type migrationQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func applyMigration(ctx context.Context, conn *sql.Conn, migration Migration) error {
	if _, err := conn.ExecContext(ctx, `BEGIN`); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockKey); err != nil {
		return fmt.Errorf("lock migration %d (%s): %w", migration.Version, migration.Name, err)
	}
	applied, err := migrationApplied(ctx, conn, migration.Version)
	if err != nil {
		return err
	}
	if applied {
		if _, err := conn.ExecContext(ctx, `ROLLBACK`); err != nil {
			return err
		}
		committed = true
		return nil
	}

	if _, err := conn.ExecContext(ctx, migration.SQL); err != nil {
		return fmt.Errorf("apply migration %d (%s): %w", migration.Version, migration.Name, err)
	}

	if _, err := conn.ExecContext(ctx,
		`INSERT INTO schema_migrations(version, name) VALUES($1, $2)`,
		migration.Version,
		migration.Name,
	); err != nil {
		return fmt.Errorf("record migration %d (%s): %w", migration.Version, migration.Name, err)
	}

	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return err
	}
	committed = true
	return nil
}

func migrationApplied(ctx context.Context, db migrationQuerier, version int) (bool, error) {
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(1) FROM schema_migrations WHERE version = $1`, version).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}
