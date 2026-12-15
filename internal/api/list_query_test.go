package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/NetUnion/pve-manage/internal/model"
)

type testVMSeed struct {
	owner      string
	clusterKey string
	vmid       int
	shared     string
	metrics    string
	password   string
	managed    bool
	deletedAt  *string
}

func insertTestVM(t *testing.T, ctx context.Context, database *sql.DB, seed testVMSeed) int64 {
	t.Helper()
	if seed.owner == "" {
		seed.owner = "alice"
	}
	if seed.clusterKey == "" {
		seed.clusterKey = "lab"
	}
	if seed.shared == "" {
		seed.shared = "[]"
	}
	if seed.metrics == "" {
		seed.metrics = "[]"
	}
	if seed.password == "" {
		seed.password = "secret"
	}
	now := "2026-11-01T00:00:00Z"
	var deleted any
	if seed.deletedAt != nil {
		deleted = *seed.deletedAt
	}
	var id int64
	err := database.QueryRowContext(ctx, `
		INSERT INTO vms (
			owner_username, cluster_key, vmid, vmname, ip, node, target_node, password,
			sshkeys_json, shared_usernames_json, security_group_name, uestc_restricted,
			config_json, prefer_status_json, real_status_json, sync_state, version,
			created_at, updated_at, deleted_at, managed, metrics_json
		) VALUES ($1, $2, $3, $4, host(inet '10.0.0.0' + $3::integer::bigint), 'node1', 'node1', $5, '["ssh-ed25519 KEY"]', $6, '', 0,
			'{"cpu":2}', '{}', '{}', 'ready', 3, $7, $7, $8, $9, $10)
		RETURNING id
	`,
		seed.owner, seed.clusterKey, seed.vmid, fmt.Sprintf("vm-%d", seed.vmid), seed.password,
		seed.shared, now, deleted, boolToInt(seed.managed), seed.metrics,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert test VM: %v", err)
	}
	return id
}

func testMetricsJSON(t *testing.T, points []vmMetricPoint) string {
	t.Helper()
	data, err := json.Marshal(points)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestListVMsPushesFiltersAndSummarizesMetrics(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 110, managed: true, password: "alice-secret", metrics: testMetricsJSON(t, []vmMetricPoint{
		{Time: "2026-11-01T00:00:00Z", CPU: 0.25, Memory: 0.5, DiskRead: 0.125, DiskWrite: 0.25, DiskIO: 0.375, Network: 0.5},
		{Time: "2026-11-01T00:01:00Z", CPU: 0.75, Memory: 1.5, DiskRead: 0.25, DiskWrite: 0.5, DiskIO: 0.625, Network: 1},
	})})
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "bob", vmid: 105, shared: `["alice","carol"]`, managed: true, metrics: "[]"})
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "bob", vmid: 107, shared: `["bob"]`, managed: true})
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 104, managed: false})
	deletedAt := "2026-11-02T00:00:00Z"
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 101, managed: true, deletedAt: &deletedAt})
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "dave", clusterKey: "alpha", vmid: 200, shared: `["carol","alice"]`, managed: true})

	server := &Server{db: database}
	items, err := server.listVMsForUser(ctx, &model.User{Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3: %+v", len(items), items)
	}
	gotOrder := []string{
		fmt.Sprintf("%s/%d", items[0].ClusterKey, items[0].VMID),
		fmt.Sprintf("%s/%d", items[1].ClusterKey, items[1].VMID),
		fmt.Sprintf("%s/%d", items[2].ClusterKey, items[2].VMID),
	}
	wantOrder := []string{"alpha/200", "lab/105", "lab/110"}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
		}
	}

	ownerItem := items[2]
	if ownerItem.Password != "" {
		t.Fatalf("list query read password: %q", ownerItem.Password)
	}
	if ownerItem.MetricsHistory != nil {
		t.Fatalf("list included metrics history: %+v", ownerItem.MetricsHistory)
	}
	if len(ownerItem.SSHKeys) != 1 || len(ownerItem.SharedUsernames) != 0 {
		t.Fatalf("row fields were not preserved: ssh=%v shared=%v", ownerItem.SSHKeys, ownerItem.SharedUsernames)
	}
	if string(ownerItem.Config) != `{"cpu":2}` || ownerItem.Version != 3 {
		t.Fatalf("config/version not preserved: %s v%d", ownerItem.Config, ownerItem.Version)
	}
	if ownerItem.Metrics == nil {
		t.Fatal("expected metrics summary")
	}
	if ownerItem.Metrics.WindowSeconds != 2592000 || ownerItem.Metrics.Samples != 2 {
		t.Fatalf("unexpected metrics metadata: %+v", ownerItem.Metrics)
	}
	if ownerItem.Metrics.CPU != 0.5 || ownerItem.Metrics.Memory != 1 || ownerItem.Metrics.DiskIO != 0.5 || ownerItem.Metrics.Network != 0.75 {
		t.Fatalf("unexpected metrics averages: %+v", ownerItem.Metrics)
	}
	if items[1].Metrics != nil {
		t.Fatalf("empty metrics should omit summary: %+v", items[1].Metrics)
	}
	if got := items[1].SharedUsernames; len(got) != 2 || got[0] != "alice" || got[1] != "carol" {
		t.Fatalf("shared usernames not preserved: %v", got)
	}

	payload, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(payload), "metrics_history") {
		t.Fatalf("list response contains metrics_history: %s", payload)
	}
	if strings.Contains(string(payload), "password") {
		t.Fatalf("list response contains password: %s", payload)
	}

	adminItems, err := server.listVMsForUser(ctx, &model.User{Username: "admin-user", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(adminItems) != 0 {
		t.Fatalf("normal list should not bypass visibility for admins, got %d items", len(adminItems))
	}
}

func TestListVMsRejectsInvalidSharedUsernameShapes(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	for i, shared := range []string{`["alice",42]`, `{"alice":true}`, `"alice"`} {
		insertTestVM(t, ctx, database, testVMSeed{owner: "bob", vmid: 150 + i, shared: shared, managed: true})
	}
	insertTestVM(t, ctx, database, testVMSeed{owner: "bob", vmid: 160, shared: `["alice",null]`, managed: true})

	server := &Server{db: database}
	items, err := server.listVMsForUser(ctx, &model.User{Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].VMID != 160 {
		t.Fatalf("malformed shared usernames changed visibility: %+v", items)
	}
}

func TestListAllVMsIncludesUnmanagedAndKeepsAggregatedMetrics(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "bob", clusterKey: "lab", vmid: 105, shared: `["alice"]`, managed: true})
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", clusterKey: "alpha", vmid: 200, managed: false, metrics: testMetricsJSON(t, []vmMetricPoint{
		{Time: "2026-11-01T00:00:00Z", CPU: 0.5, Memory: 1.5, DiskIO: 0.25, Network: 0.125},
	})})
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", clusterKey: "lab", vmid: 104, managed: true})
	deletedAt := "2026-11-02T00:00:00Z"
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", clusterKey: "lab", vmid: 101, managed: true, deletedAt: &deletedAt})

	server := &Server{db: database}
	items, err := server.listAllVMs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	gotOrder := []string{
		fmt.Sprintf("%s/%d", items[0].ClusterKey, items[0].VMID),
		fmt.Sprintf("%s/%d", items[1].ClusterKey, items[1].VMID),
		fmt.Sprintf("%s/%d", items[2].ClusterKey, items[2].VMID),
	}
	wantOrder := []string{"alpha/200", "lab/104", "lab/105"}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
		}
	}
	if items[0].Managed {
		t.Fatal("admin inventory must include unmanaged VMs")
	}
	if items[0].Metrics == nil || items[0].Metrics.Samples != 1 || items[0].Metrics.CPU != 0.5 || items[0].Metrics.DiskIO != 0.25 || items[0].Metrics.Network != 0.125 {
		t.Fatalf("unexpected admin metrics: %+v", items[0].Metrics)
	}
	if items[1].Metrics != nil || items[2].Metrics != nil {
		t.Fatalf("empty metrics should be nil: %+v %+v", items[1].Metrics, items[2].Metrics)
	}

}

func TestListVMsTreatsEmptyMetricsAsNoSummary(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	values := []string{"[]", "", "   ", strings.Repeat(" ", 12), "null"}
	for i, raw := range values {
		id := insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 300 + i, managed: true, metrics: "[]"})
		if raw == "" {
			if _, err := database.ExecContext(ctx, `UPDATE vms SET metrics_json = '' WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
		} else if _, err := database.ExecContext(ctx, `UPDATE vms SET metrics_json = $1 WHERE id = $2`, raw, id); err != nil {
			t.Fatal(err)
		}
	}
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 310, managed: true, metrics: testMetricsJSON(t, []vmMetricPoint{
		{Time: "2026-11-01T00:00:00Z", CPU: 0.25, Memory: 0.5, DiskIO: 0.75, Network: 0.125},
	})})

	server := &Server{db: database}
	items, err := server.listVMsForUser(ctx, &model.User{Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != len(values)+1 {
		t.Fatalf("got %d items, want %d", len(items), len(values)+1)
	}
	for i := range values {
		if items[i].Metrics != nil {
			t.Fatalf("metrics for %q should be nil: %+v", values[i], items[i].Metrics)
		}
	}
	if items[len(values)].Metrics == nil || items[len(values)].Metrics.Samples != 1 {
		t.Fatalf("valid metrics missing: %+v", items[len(values)].Metrics)
	}
}

func TestGetVMReadsMetricsAfterVisibilityAndKeepsFullHistory(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	points := []vmMetricPoint{
		{Time: "2026-11-01T00:00:00Z", CPU: 0.25, Memory: 0.5, DiskRead: 0.125, DiskWrite: 0.25, DiskIO: 0.375, Network: 0.5},
		{Time: "2026-11-01T00:01:00Z", CPU: 0.75, Memory: 1.5, DiskRead: 0.5, DiskWrite: 0.25, DiskIO: 0.75, Network: 1},
	}
	id := insertTestVM(t, ctx, database, testVMSeed{
		owner: "alice", vmid: 400, shared: `["bob"]`, managed: true, password: "alice-password",
		metrics: testMetricsJSON(t, points),
	})

	server := &Server{db: database}
	meta, err := server.loadVMMeta(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Password != "" || meta.MetricsHistory != nil || meta.Metrics != nil {
		t.Fatalf("lightweight metadata loaded secrets/history: password=%q history=%v metrics=%+v", meta.Password, meta.MetricsHistory, meta.Metrics)
	}
	if meta.OwnerUsername != "alice" || len(meta.SharedUsernames) != 1 || meta.SharedUsernames[0] != "bob" {
		t.Fatalf("metadata not loaded for authorization: %+v", meta)
	}
	if !server.vmVisibleToCurrentUser(meta, &model.User{Username: "bob"}) {
		t.Fatal("shared user should be able to see VM")
	}
	if server.vmVisibleToCurrentUser(meta, &model.User{Username: "carol"}) {
		t.Fatal("unrelated user should not see VM")
	}

	password, history, err := server.loadVMMetricsAndPassword(ctx, id, false)
	if err != nil {
		t.Fatal(err)
	}
	if password != "" {
		t.Fatalf("non-owner read password: %q", password)
	}
	if len(history) != len(points) {
		t.Fatalf("got %d history points, want %d", len(history), len(points))
	}
	if history[0] != points[0] || history[1] != points[1] {
		t.Fatalf("history points were mangled: got %+v want %+v", history, points)
	}

	ownerPassword, ownerHistory, err := server.loadVMMetricsAndPassword(ctx, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if ownerPassword != "alice-password" || len(ownerHistory) != len(points) {
		t.Fatalf("owner read failed: password=%q history=%d", ownerPassword, len(ownerHistory))
	}

	full, err := server.loadVMRow(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if full.Password != "alice-password" || len(full.MetricsHistory) != len(points) {
		t.Fatalf("loadVMRow contract changed: password=%q history=%d", full.Password, len(full.MetricsHistory))
	}
}

func TestListVMsUsesStoredSummaryWithoutFallback(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	id := insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 510, managed: true, metrics: "[]"})
	if _, err := database.ExecContext(ctx, `
		UPDATE vms
		SET metrics_json = '{', metrics_samples = 5, metrics_cpu = 0.25,
		    metrics_memory = 0.5, metrics_disk_io = 0.75, metrics_network = 1
		WHERE id = $1
	`, id); err != nil {
		t.Fatal(err)
	}

	server := &Server{db: database}
	items, err := server.listAllVMs(ctx)
	if err != nil {
		t.Fatalf("stored summary unexpectedly ran metrics fallback: %v", err)
	}
	if len(items) != 1 || items[0].Metrics == nil {
		t.Fatalf("stored metrics missing: %+v", items)
	}
	got := items[0].Metrics
	if got.Samples != 5 || got.CPU != 0.25 || got.Memory != 0.5 || got.DiskIO != 0.75 || got.Network != 1 || got.WindowSeconds != 2592000 {
		t.Fatalf("stored metrics mismatch: %+v", got)
	}
}

func TestListVMsSurfacesInvalidMetricsJSON(t *testing.T) {
	database := performanceDatabase(t)
	ctx := context.Background()
	_ = insertTestVM(t, ctx, database, testVMSeed{owner: "alice", vmid: 500, managed: true, metrics: `[{"cpu":}`})

	server := &Server{db: database}
	if _, err := server.listVMsForUser(ctx, &model.User{Username: "alice"}); err == nil {
		t.Fatal("expected invalid metrics_json to surface a SQL error")
	}
}
