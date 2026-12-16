package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	"github.com/NetUnion/pve-manage/internal/testutil"
)

func TestClusterOverviewContractPermissionsAndHistory(t *testing.T) {
	database := testutil.OpenIsolatedPostgreSQL(t)
	for _, user := range []struct {
		name  string
		admin int
	}{{"alice", 0}, {"admin", 1}} {
		if _, err := database.Exec(`
			INSERT INTO users(username,email,name,groups_json,is_active,is_admin,created_at,updated_at)
			VALUES($1,$1 || '@example.test',$1,'[]',1,$2,'2026-12-01T00:00:00Z','2026-12-01T00:00:00Z')
		`, user.name, user.admin); err != nil {
			t.Fatal(err)
		}
	}

	cluster := config.Cluster{
		Name: "Lab", Limit: 1000, StartVMID: 100,
		CPU: map[string]config.CPUClass{"any": {Node: []string{"pve2", "pve1"}}},
		Storage: map[string]config.StorageClass{
			"shared": {Name: "Remote Shared", Node: []string{"pve1", "pve2"}},
			"local":  {Name: "Local ZFS"},
		},
	}
	handler, err := newContractHandlerWithConfig(t, database, func(cfg *config.App) {
		cfg.Root.Cluster = map[string]config.Cluster{
			"lab": cluster,
			"empty": {Name: "Empty", Limit: 100, StartVMID: 1000,
				CPU: map[string]config.CPUClass{}, Storage: map[string]config.StorageClass{}},
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture := &contractFixture{t: t, db: database, handler: handler}
	unauthenticated := fixture.request(http.MethodGet, "/api/cluster-overview", "")
	contractRequireStatus(t, unauthenticated, http.StatusUnauthorized)

	now := time.Now().UTC().Truncate(time.Microsecond)
	vmsAt := now
	bucket := now.Truncate(5 * time.Minute).Add(-10 * time.Minute)
	current := bucket.Add(3 * time.Minute)
	earlier := bucket.Add(time.Minute)
	previousBucket := bucket.Add(-4 * time.Minute)
	old := now.Add(-25 * time.Hour)
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO cluster_overview_state(cluster_key,nodes_at,storage_at,vms_at) VALUES('lab',$1,$1,$2)`, []any{current, vmsAt}},
		{`INSERT INTO cluster_node_samples(cluster_key,node,status,cpu_model,cpus,cpu_ratio,mem_used,mem_total,recorded_at) VALUES
			('lab','pve1','online','Intel Xeon',8,0.25,1024,4096,$1),
			('lab','pve1','online','Intel Xeon',8,0.10,512,4096,$2),
			('lab','pve1','online','Intel Xeon',8,0.50,2048,4096,$3),
			('lab','pve1','online','Intel Xeon',8,0.90,4096,4096,$4),
			('lab','pve2','offline','AMD EPYC',NULL,NULL,NULL,NULL,$1)`, []any{current, earlier, previousBucket, old}},
		{`INSERT INTO cluster_node_vm_counts(cluster_key,node,vm_count,recorded_at) VALUES
			('lab','pve1',7,$1),('lab','pve2',0,$1)`, []any{vmsAt}},
		{`INSERT INTO cluster_storage_samples(cluster_key,storage_key,identity_node,storage_type,shared,nodes_json,available_nodes_json,used,total,recorded_at) VALUES
			('lab','shared','','rbd',true,'["pve1","pve2"]','["pve1"]',100,200,$1),
			('lab','shared','','rbd',true,'["pve1","pve2"]','["pve1"]',50,200,$2),
			('lab','shared','','rbd',true,'["pve1","pve2"]','["pve1"]',25,200,$3),
			('lab','local','pve1','zfspool',false,'["pve1"]','["pve1"]',10,100,$1),
			('lab','local','pve2','zfspool',false,'["pve2"]','[]',NULL,NULL,$1),
			('lab','unlisted-private','pve1','dir',false,'["pve1"]','["pve1"]',5,10,$1)`, []any{current, earlier, previousBucket}},
	} {
		if _, err := database.Exec(statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(`
		INSERT INTO vms(owner_username,cluster_key,vmid,vmname,ip,node,target_node,password,sshkeys_json,shared_usernames_json,security_group_name,config_json,prefer_status_json,real_status_json,sync_state,managed,created_at,updated_at,deleted_at) VALUES
			('alice','lab',100,'owned','10.0.0.100/24','pve1','pve1','secret','[]','[]','','{"cpu_cores":2,"memory_gb":2}','{}','{}','synced',1,$1,$1,NULL),
			('alice','lab',101,'pending','10.0.0.101/24',NULL,'pve1','secret','[]','[]','','{"cpu_cores":1,"memory_gb":1}','{}','{}','pending',1,$1,$1,NULL),
			('bob','lab',102,'unmanaged','10.0.0.102/24','pve1','pve1','secret','[]','[]','','{"cpu_cores":99,"memory_gb":99}','{}','{}','synced',0,$1,$1,NULL),
			('alice','lab',103,'deleted','10.0.0.103/24','pve1','pve1','secret','[]','[]','','{"cpu_cores":50,"memory_gb":50}','{}','{}','deleted',1,$1,$1,$1)
	`, current.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}

	normal := fixture.request(http.MethodGet, "/api/cluster-overview", "alice")
	contractRequireStatus(t, normal, http.StatusOK)
	if strings.Contains(normal.Body.String(), "unlisted-private") {
		t.Fatalf("normal user received unconfigured storage: %s", normal.Body.String())
	}
	for _, forbidden := range []string{`"owner_username"`, `"vmid"`, `"ip"`, `"token"`, `"password"`, `"error"`} {
		if strings.Contains(normal.Body.String(), forbidden) {
			t.Fatalf("overview leaked forbidden field %s: %s", forbidden, normal.Body.String())
		}
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(normal.Body.Bytes(), &root); err != nil {
		t.Fatal(err)
	}
	if len(root) != 1 || root["clusters"] == nil {
		t.Fatalf("unexpected response envelope: %s", normal.Body.String())
	}
	var response clusterOverviewResponse
	if err := json.Unmarshal(normal.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Clusters) != 2 {
		t.Fatalf("clusters = %d, want lab and empty", len(response.Clusters))
	}
	lab := overviewTestCluster(t, response, "lab")
	if lab.NodesAt == nil || lab.StorageAt == nil || len(lab.Nodes) != 2 || len(lab.Storages) != 3 {
		t.Fatalf("lab overview incomplete: %+v", lab)
	}
	pve1 := overviewTestNode(t, lab, "pve1")
	if pve1.Status != "online" || pve1.CPUModel == nil || *pve1.CPUModel != "Intel Xeon" || pve1.CPUs == nil || *pve1.CPUs != 8 ||
		pve1.CPURatio == nil || *pve1.CPURatio != 0.25 || pve1.MemUsed == nil || *pve1.MemUsed != 1024 || pve1.MemTotal == nil || *pve1.MemTotal != 4096 ||
		pve1.VMCount == nil || *pve1.VMCount != 7 || pve1.AllocatedCPU == nil || *pve1.AllocatedCPU != 3 || pve1.AllocatedMem == nil || *pve1.AllocatedMem != 3*1024*1024*1024 {
		t.Fatalf("pve1 current values mismatch: %+v", pve1)
	}
	if len(pve1.History) != 2 || pve1.History[1].At != current.Format(time.RFC3339Nano) || pve1.History[1].CPURatio == nil || *pve1.History[1].CPURatio != 0.25 ||
		pve1.History[1].MemRatio == nil || *pve1.History[1].MemRatio != 0.25 || pve1.History[0].CPURatio == nil || *pve1.History[0].CPURatio != 0.5 {
		t.Fatalf("24h node history was not downsampled to latest bucket values: %+v", pve1.History)
	}
	pve2 := overviewTestNode(t, lab, "pve2")
	if pve2.CPUs != nil || pve2.CPURatio != nil || pve2.MemUsed != nil || pve2.MemTotal != nil || pve2.VMCount == nil || *pve2.VMCount != 0 {
		t.Fatalf("offline/known-zero values were conflated: %+v", pve2)
	}
	shared := overviewTestStorage(t, lab.Storages, "shared", "")
	if !shared.Shared || !shared.Configured || shared.Name != "Remote Shared" || len(shared.Nodes) != 2 || len(shared.AvailableNodes) != 1 || shared.AvailableNodes[0] != "pve1" || shared.Used == nil || *shared.Used != 100 || shared.Total == nil || *shared.Total != 200 || len(shared.History) != 2 || shared.History[1].UsedRatio == nil || *shared.History[1].UsedRatio != 0.5 {
		t.Fatalf("shared storage mismatch: %+v", shared)
	}
	local2 := overviewTestStorage(t, lab.Storages, "local", "pve2")
	if local2.Used != nil || local2.Total != nil || len(local2.AvailableNodes) != 0 || len(local2.History) != 1 || local2.History[0].UsedRatio != nil {
		t.Fatalf("missing local storage values became zero: %+v", local2)
	}
	empty := overviewTestCluster(t, response, "empty")
	if empty.NodesAt != nil || empty.StorageAt != nil || empty.Nodes == nil || empty.Storages == nil || len(empty.Nodes) != 0 || len(empty.Storages) != 0 {
		t.Fatalf("empty cluster contract mismatch: %+v", empty)
	}

	adminRecord := fixture.request(http.MethodGet, "/api/cluster-overview", "admin")
	contractRequireStatus(t, adminRecord, http.StatusOK)
	var admin clusterOverviewResponse
	if err := json.Unmarshal(adminRecord.Body.Bytes(), &admin); err != nil {
		t.Fatal(err)
	}
	adminLab := overviewTestCluster(t, admin, "lab")
	if len(adminLab.Storages) != 4 {
		t.Fatalf("admin storages = %d, want configured and unconfigured: %+v", len(adminLab.Storages), adminLab.Storages)
	}
	hidden := overviewTestStorage(t, adminLab.Storages, "unlisted-private", "pve1")
	if hidden.Configured || hidden.Name != hidden.Key || !strings.Contains(adminRecord.Body.String(), "unlisted-private") {
		t.Fatalf("admin unconfigured storage mismatch: %+v", hidden)
	}
}

func TestClusterOverviewHistoryRanges(t *testing.T) {
	database := testutil.OpenIsolatedPostgreSQL(t)
	if _, err := database.Exec(`
		INSERT INTO users(username,email,name,groups_json,is_active,is_admin,created_at,updated_at)
		VALUES('admin','admin@example.test','Admin','[]',1,1,'2026-12-01T00:00:00Z','2026-12-01T00:00:00Z')
	`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, database, func(cfg *config.App) {
		cfg.Root.Cluster = map[string]config.Cluster{
			"lab": {
				Name: "Lab", Limit: 100, StartVMID: 100,
				CPU:     map[string]config.CPUClass{"any": {Node: []string{"pve1"}}},
				Storage: map[string]config.StorageClass{"local": {Name: "Local"}},
			},
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := database.Exec(`INSERT INTO cluster_overview_state(cluster_key,nodes_at,storage_at) VALUES('lab',$1,$1)`, now); err != nil {
		t.Fatal(err)
	}
	for _, age := range []time.Duration{0, 30 * time.Minute, 2 * time.Hour, 48 * time.Hour, 8 * 24 * time.Hour} {
		at := now.Add(-age)
		if _, err := database.Exec(`
			INSERT INTO cluster_node_samples(cluster_key,node,status,cpu_model,cpus,cpu_ratio,mem_used,mem_total,recorded_at)
			VALUES('lab','pve1','online','Intel Xeon',8,0.25,1024,4096,$1)
		`, at); err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(`
			INSERT INTO cluster_storage_samples(cluster_key,storage_key,identity_node,storage_type,shared,nodes_json,available_nodes_json,used,total,recorded_at)
			VALUES('lab','local','pve1','zfspool',false,'["pve1"]','["pve1"]',100,200,$1)
		`, at); err != nil {
			t.Fatal(err)
		}
	}

	fixture := &contractFixture{t: t, db: database, handler: handler}
	for _, test := range []struct {
		name       string
		path       string
		rangeValue string
		window     time.Duration
		bucket     string
		historyLen int
	}{
		{name: "default", path: "/api/cluster-overview", rangeValue: "", window: 24 * time.Hour, bucket: clusterOverviewFineBucket, historyLen: 3},
		{name: "1h", path: "/api/cluster-overview?range=1h", rangeValue: "1h", window: time.Hour, bucket: clusterOverviewMinuteBucket, historyLen: 2},
		{name: "6h", path: "/api/cluster-overview?range=6h", rangeValue: "6h", window: 6 * time.Hour, bucket: clusterOverviewFineBucket, historyLen: 3},
		{name: "24h", path: "/api/cluster-overview?range=24h", rangeValue: "24h", window: 24 * time.Hour, bucket: clusterOverviewFineBucket, historyLen: 3},
		{name: "7d", path: "/api/cluster-overview?range=7d", rangeValue: "7d", window: 7 * 24 * time.Hour, bucket: clusterOverviewWideBucket, historyLen: 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			window, bucket, ok := clusterOverviewRange(test.rangeValue)
			if !ok || window != test.window || bucket != test.bucket {
				t.Fatalf("range %q = (%v, %q, %v), want (%v, %q, true)", test.rangeValue, window, bucket, ok, test.window, test.bucket)
			}
			record := fixture.request(http.MethodGet, test.path, "admin")
			contractRequireStatus(t, record, http.StatusOK)
			var response clusterOverviewResponse
			if err := json.Unmarshal(record.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			lab := overviewTestCluster(t, response, "lab")
			node := overviewTestNode(t, lab, "pve1")
			storage := overviewTestStorage(t, lab.Storages, "local", "pve1")
			if len(node.History) != test.historyLen || len(storage.History) != test.historyLen {
				t.Fatalf("history lengths = node %d, storage %d; want %d", len(node.History), len(storage.History), test.historyLen)
			}
		})
	}

	invalid := fixture.request(http.MethodGet, "/api/cluster-overview?range=5m", "admin")
	contractRequireStatus(t, invalid, http.StatusBadRequest)
	if !strings.Contains(invalid.Body.String(), `"error":"invalid range"`) {
		t.Fatalf("invalid range body = %s", invalid.Body.String())
	}
}

func TestClusterOverviewUsesExactSnapshotsAndExpiresVMCounts(t *testing.T) {
	database := testutil.OpenIsolatedPostgreSQL(t)
	if _, err := database.Exec(`
		INSERT INTO users(username,email,name,groups_json,is_active,is_admin,created_at,updated_at)
		VALUES('admin','admin@example.test','Admin','[]',1,1,'2026-12-01T00:00:00Z','2026-12-01T00:00:00Z')
	`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, database, func(cfg *config.App) {
		cfg.Root.Cluster = map[string]config.Cluster{
			"lab": {
				Name: "Lab", Limit: 100, StartVMID: 100,
				CPU:     map[string]config.CPUClass{"any": {Node: []string{"pve-missing", "pve-config"}}},
				Storage: map[string]config.StorageClass{"shared": {Name: "Configured shared"}},
			},
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	previous := now.Add(-time.Hour)
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO cluster_overview_state(cluster_key,nodes_at,storage_at,vms_at) VALUES('lab',$1,$1,$1)`, []any{now}},
		{`INSERT INTO cluster_node_samples(cluster_key,node,status,cpu_model,cpus,cpu_ratio,mem_used,mem_total,recorded_at) VALUES
			('lab', 'pve-config', 'offline', 'Old CPU', 4, NULL, NULL, NULL, $2),
			('lab', 'pve-config', 'online', 'Current CPU', 16, 0.75, 300, 400, $1),
			('lab', 'pve-missing', 'online', 'Removed CPU', 99, 0.9, 9, 9, $2),
			('lab', 'pve-retired', 'online', 'Retired CPU', 32, 0.5, 5, 10, $2),
			('lab', 'pve-extra', 'online', 'Extra CPU', 8, 0.25, 100, 200, $1)`, []any{now, previous}},
		{`INSERT INTO cluster_node_vm_counts(cluster_key,node,vm_count,recorded_at) VALUES
			('lab', 'pve-config', 7, $1),
			('lab', 'pve-extra', 0, $1),
			('lab', 'pve-missing', 0, $1),
			('lab', 'pve-retired', 99, $2)`, []any{now, previous}},
		{`INSERT INTO cluster_storage_samples(cluster_key,storage_key,identity_node,storage_type,shared,nodes_json,available_nodes_json,used,total,recorded_at) VALUES
			('lab', 'shared', '', 'rbd', true, '["pve-config","pve-extra"]', '["pve-config","pve-extra"]', 10, 100, $2),
			('lab', 'shared', '', 'rbd', true, '["pve-config","pve-extra"]', '["pve-config","pve-extra"]', 25, 100, $1),
			('lab', 'retired-storage', 'pve-retired', 'dir', false, '["pve-retired"]', '["pve-retired"]', 1, 2, $2)`, []any{now, previous}},
	} {
		if _, err := database.Exec(statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}

	fixture := &contractFixture{t: t, db: database, handler: handler}
	request := func() clusterOverviewResponse {
		t.Helper()
		record := fixture.request(http.MethodGet, "/api/cluster-overview", "admin")
		contractRequireStatus(t, record, http.StatusOK)
		var response clusterOverviewResponse
		if err := json.Unmarshal(record.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response
	}

	response := request()
	lab := overviewTestCluster(t, response, "lab")
	if len(lab.Nodes) != 3 {
		t.Fatalf("current nodes = %+v, want two configured names and the current unconfigured PVE node", lab.Nodes)
	}
	for _, node := range lab.Nodes {
		if node.Name == "pve-retired" {
			t.Fatalf("retired node from an older snapshot was exposed: %+v", lab.Nodes)
		}
	}
	configured := overviewTestNode(t, lab, "pve-config")
	if configured.Status != "online" || configured.CPUModel == nil || *configured.CPUModel != "Current CPU" || configured.CPURatio == nil || *configured.CPURatio != 0.75 || configured.VMCount == nil || *configured.VMCount != 7 {
		t.Fatalf("node was not read from nodes_at: %+v", configured)
	}
	missing := overviewTestNode(t, lab, "pve-missing")
	if missing.Status != "unknown" || missing.CPUModel != nil || missing.CPUs != nil || missing.VMCount == nil || *missing.VMCount != 0 {
		t.Fatalf("configured but omitted node must have an unknown current snapshot: %+v", missing)
	}
	extra := overviewTestNode(t, lab, "pve-extra")
	if extra.Status != "online" || extra.CPUs == nil || *extra.CPUs != 8 || extra.VMCount == nil || *extra.VMCount != 0 {
		t.Fatalf("unconfigured PVE node or its known-zero VM count is missing: %+v", extra)
	}
	if len(lab.Storages) != 1 {
		t.Fatalf("retired storage escaped its storage_at snapshot: %+v", lab.Storages)
	}
	shared := overviewTestStorage(t, lab.Storages, "shared", "")
	if shared.Used == nil || *shared.Used != 25 || len(shared.Nodes) != 1 || shared.Nodes[0] != "pve-config" || len(shared.AvailableNodes) != 1 || shared.AvailableNodes[0] != "pve-config" {
		t.Fatalf("current storage values or configured creation scope changed: %+v", shared)
	}

	stale := now.Add(-clusterOverviewVMStaleAfter - time.Second)
	if _, err := database.Exec(`UPDATE cluster_overview_state SET vms_at=$1 WHERE cluster_key='lab'`, stale); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE cluster_node_vm_counts SET recorded_at=$1 WHERE cluster_key='lab'`, stale); err != nil {
		t.Fatal(err)
	}
	lab = overviewTestCluster(t, request(), "lab")
	for _, node := range lab.Nodes {
		if node.VMCount != nil {
			t.Errorf("expired vms_at left VM count visible for %s: %d", node.Name, *node.VMCount)
		}
	}
}

func overviewTestCluster(t *testing.T, response clusterOverviewResponse, key string) clusterOverviewCluster {
	t.Helper()
	for _, cluster := range response.Clusters {
		if cluster.Key == key {
			return cluster
		}
	}
	t.Fatalf("cluster %q missing", key)
	return clusterOverviewCluster{}
}

func overviewTestNode(t *testing.T, cluster clusterOverviewCluster, name string) clusterOverviewNode {
	t.Helper()
	for _, node := range cluster.Nodes {
		if node.Name == name {
			return node
		}
	}
	t.Fatalf("node %q missing", name)
	return clusterOverviewNode{}
}

func overviewTestStorage(t *testing.T, storages []clusterOverviewStorage, key, node string) clusterOverviewStorage {
	t.Helper()
	for _, storage := range storages {
		if storage.Key != key {
			continue
		}
		if node == "" && storage.Shared || node != "" && !storage.Shared && len(storage.Nodes) == 1 && storage.Nodes[0] == node {
			return storage
		}
	}
	t.Fatalf("storage %q on %q missing: %+v", key, node, storages)
	return clusterOverviewStorage{}
}
