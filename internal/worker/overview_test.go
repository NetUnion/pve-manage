package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	"github.com/NetUnion/pve-manage/internal/pve"
	"github.com/NetUnion/pve-manage/internal/testutil"
)

func TestClusterOverviewCollectionIsolationAndStorageDeduplication(t *testing.T) {
	hardwareCalls := map[string]int{}
	var hardwareCallsMu sync.Mutex
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/cluster/resources":
			switch r.URL.Query().Get("type") {
			case "node":
				_, _ = io.WriteString(w, `{"data":[{"node":"pve1","status":"online","cpu":0.25,"maxcpu":8,"mem":1024,"maxmem":4096},{"node":"pve2","status":"offline"},{"node":"pve-no-maxcpu","status":"online","cpu":0.5},{"node":"pve-invalid-cpu","status":"online","cpu":-0.25,"maxcpu":8}]}`)
			case "storage":
				_, _ = io.WriteString(w, `{"data":[
					{"storage":"ceph","node":"pve1","plugintype":"rbd","shared":1,"status":"available","disk":100,"maxdisk":1000},
					{"storage":"ceph","node":"pve2","plugintype":"rbd","shared":1,"status":"available","disk":100,"maxdisk":1000},
					{"storage":"local","node":"pve1","plugintype":"zfspool","shared":0,"status":"available","disk":50,"maxdisk":100},
					{"storage":"local","node":"pve2","plugintype":"zfspool","shared":0,"status":"unknown"},
					{"storage":"unlisted","node":"pve1","plugintype":"dir","shared":0,"status":"available","disk":5,"maxdisk":10}
				]}`)
			case "vm":
				_, _ = io.WriteString(w, `{"data":[
					{"id":"qemu/100","node":"pve1","type":"qemu","vmid":100,"status":"running","name":"one"},
					{"id":"qemu/101","node":"pve1","type":"qemu","vmid":101,"status":"stopped","name":"two"},
					{"id":"qemu/101","node":"pve1","type":"qemu","vmid":101,"status":"stopped","name":"duplicate"},
					{"id":"qemu/102","node":"pve2","type":"qemu","vmid":102,"status":"stopped","name":"three"},
					{"id":"lxc/200","node":"pve1","type":"lxc","vmid":200,"status":"running","name":"not-qemu"}
				]}`)
			default:
				http.Error(w, "wrong resource type", http.StatusBadRequest)
			}
		case "/api2/json/nodes/pve1/status", "/api2/json/nodes/pve2/status":
			hardwareCallsMu.Lock()
			hardwareCalls[r.URL.Path]++
			hardwareCallsMu.Unlock()
			_, _ = io.WriteString(w, `{"data":{"cpuinfo":{"model":"Intel Xeon","cpus":8},"memory":{"used":999,"total":9999}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer healthy.Close()
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "sensitive upstream failure", http.StatusServiceUnavailable)
	}))
	defer broken.Close()

	newCluster := func() config.Cluster {
		return config.Cluster{
			Name: "Lab", Limit: 100, StartVMID: 100,
			CPU: map[string]config.CPUClass{"any": {Node: []string{"pve2", "pve1"}}},
			Storage: map[string]config.StorageClass{
				"ceph":  {Name: "Shared", Node: []string{"pve1", "pve2"}},
				"local": {Name: "Local"},
			},
		}
	}
	cfg := &config.App{
		Root: config.Root{Cluster: map[string]config.Cluster{"healthy": newCluster(), "broken": newCluster()}},
		Tokens: config.TokenFile{Cluster: map[string]config.ClusterToken{
			"healthy": {Site: healthy.URL, Token: "root@pam!test=secret"},
			"broken":  {Site: broken.URL, Token: "root@pam!test=secret"},
		}},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := New(logger, testutil.OpenIsolatedPostgreSQL(t), cfg, pve.NewClient(logger, cfg.Tokens))

	if err := worker.syncNodeSamples(t.Context()); err == nil {
		t.Fatal("broken cluster should be reported after healthy cluster is sampled")
	}
	if err := worker.syncNodeSamples(t.Context()); err == nil {
		t.Fatal("second sync should retain independent failure reporting")
	}
	hardwareCallsMu.Lock()
	if hardwareCalls["/api2/json/nodes/pve1/status"] != 1 || hardwareCalls["/api2/json/nodes/pve2/status"] != 0 {
		t.Fatalf("online CPU model endpoint was not cached or offline node was queried: %+v", hardwareCalls)
	}
	hardwareCallsMu.Unlock()

	var status, model string
	var cpus, memUsed, memTotal sql.NullInt64
	var cpuRatio sql.NullFloat64
	if err := worker.db.QueryRow(`
		SELECT status,cpu_model,cpus,cpu_ratio,mem_used,mem_total
		FROM cluster_node_samples WHERE cluster_key='healthy' AND node='pve1'
		ORDER BY recorded_at DESC LIMIT 1
	`).Scan(&status, &model, &cpus, &cpuRatio, &memUsed, &memTotal); err != nil {
		t.Fatal(err)
	}
	if status != "online" || model != "Intel Xeon" || !cpus.Valid || cpus.Int64 != 8 || !cpuRatio.Valid || cpuRatio.Float64 != 0.25 || !memUsed.Valid || memUsed.Int64 != 1024 || !memTotal.Valid || memTotal.Int64 != 4096 {
		t.Fatalf("online node sample mismatch: %s %s %+v %+v %+v %+v", status, model, cpus, cpuRatio, memUsed, memTotal)
	}
	var offline bool
	if err := worker.db.QueryRow(`
		SELECT status='offline' AND cpu_model IS NULL AND cpus IS NULL AND cpu_ratio IS NULL AND mem_used IS NULL AND mem_total IS NULL
		FROM cluster_node_samples WHERE cluster_key='healthy' AND node='pve2'
		ORDER BY recorded_at DESC LIMIT 1
	`).Scan(&offline); err != nil || !offline {
		t.Fatalf("offline sample contains fake values: %v", err)
	}
	var cpuBoundaries bool
	if err := worker.db.QueryRow(`
		SELECT
			(SELECT status='online' AND cpu_ratio=0.5 FROM cluster_node_samples
			 WHERE cluster_key='healthy' AND node='pve-no-maxcpu' ORDER BY recorded_at DESC LIMIT 1)
			AND
			(SELECT status='online' AND cpu_ratio IS NULL FROM cluster_node_samples
			 WHERE cluster_key='healthy' AND node='pve-invalid-cpu' ORDER BY recorded_at DESC LIMIT 1)
	`).Scan(&cpuBoundaries); err != nil || !cpuBoundaries {
		t.Fatalf("CPU boundary samples mismatch: missing maxcpu or invalid ratio was not preserved as expected: %v", err)
	}

	if err := worker.syncStorageMetrics(t.Context()); err == nil {
		t.Fatal("broken storage cluster should be reported")
	}
	var nodesJSON, availableJSON string
	var used, total int64
	if err := worker.db.QueryRow(`
		SELECT nodes_json,available_nodes_json,used,total FROM cluster_storage_samples
		WHERE cluster_key='healthy' AND storage_key='ceph' AND identity_node=''
	`).Scan(&nodesJSON, &availableJSON, &used, &total); err != nil {
		t.Fatal(err)
	}
	var nodes, available []string
	_ = json.Unmarshal([]byte(nodesJSON), &nodes)
	_ = json.Unmarshal([]byte(availableJSON), &available)
	if used != 100 || total != 1000 || len(nodes) != 2 || len(available) != 2 {
		t.Fatalf("shared storage was summed or deduplicated incorrectly: used=%d total=%d nodes=%v available=%v", used, total, nodes, available)
	}
	var localRows int
	if err := worker.db.QueryRow(`SELECT count(*) FROM cluster_storage_samples WHERE cluster_key='healthy' AND storage_key='local'`).Scan(&localRows); err != nil || localRows != 2 {
		t.Fatalf("local storage rows = %d, want one per node; %v", localRows, err)
	}

	if err := worker.syncVMCounts(t.Context()); err == nil {
		t.Fatal("broken VM cluster should be reported")
	}
	for node, want := range map[string]int{"pve1": 2, "pve2": 1} {
		var got int
		if err := worker.db.QueryRow(`SELECT vm_count FROM cluster_node_vm_counts WHERE cluster_key='healthy' AND node=$1`, node).Scan(&got); err != nil || got != want {
			t.Fatalf("%s QEMU count = %d, want %d: %v", node, got, want, err)
		}
	}
	var healthyState, brokenState bool
	if err := worker.db.QueryRow(`
		SELECT
			(SELECT nodes_at IS NOT NULL AND storage_at IS NOT NULL AND vms_at IS NOT NULL FROM cluster_overview_state WHERE cluster_key='healthy'),
			EXISTS(SELECT FROM cluster_overview_state WHERE cluster_key='broken')
	`).Scan(&healthyState, &brokenState); err != nil || !healthyState || brokenState {
		t.Fatalf("cluster failure isolation failed: healthy=%v broken-state=%v err=%v", healthyState, brokenState, err)
	}
}

func TestOverviewIncludesUnconfiguredPVENodesAndUnknownConfiguredNodes(t *testing.T) {
	statusCalls := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/cluster/resources":
			switch r.URL.Query().Get("type") {
			case "node":
				_, _ = io.WriteString(w, `{"data":[{"node":"pve-extra","status":"online","cpu":0.25,"maxcpu":8,"mem":100,"maxmem":200}]}`)
			case "vm":
				_, _ = io.WriteString(w, `{"data":[]}`)
			default:
				http.Error(w, "wrong type", http.StatusBadRequest)
			}
		case "/api2/json/nodes/pve-extra/status":
			statusCalls <- r.URL.Path
			_, _ = io.WriteString(w, `{"data":{"cpuinfo":{"model":"Extra CPU"}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	cfg := &config.App{
		Root: config.Root{Cluster: map[string]config.Cluster{
			"lab": {CPU: map[string]config.CPUClass{"any": {Node: []string{"pve-missing"}}}},
		}},
		Tokens: config.TokenFile{Cluster: map[string]config.ClusterToken{
			"lab": {Site: server.URL, Token: "root@pam!test=secret"},
		}},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := New(logger, testutil.OpenIsolatedPostgreSQL(t), cfg, pve.NewClient(logger, cfg.Tokens))
	if err := worker.syncNodeSamples(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := worker.syncVMCounts(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(statusCalls) != 1 || <-statusCalls != "/api2/json/nodes/pve-extra/status" {
		t.Fatal("hardware status should be requested only for the reported online node")
	}
	var missingPreserved, extraPreserved, zeroCounts bool
	if err := worker.db.QueryRow(`
		SELECT
			(SELECT status='unknown' AND cpu_model IS NULL AND cpus IS NULL AND cpu_ratio IS NULL FROM cluster_node_samples
			 WHERE cluster_key='lab' AND node='pve-missing'),
			(SELECT status='online' AND cpu_model='Extra CPU' AND cpus=8 AND cpu_ratio=0.25 AND mem_used=100 AND mem_total=200
			 FROM cluster_node_samples WHERE cluster_key='lab' AND node='pve-extra'),
			(SELECT count(*)=2 AND min(vm_count)=0 AND max(vm_count)=0
			 FROM cluster_node_vm_counts WHERE cluster_key='lab')
	`).Scan(&missingPreserved, &extraPreserved, &zeroCounts); err != nil {
		t.Fatal(err)
	}
	if !missingPreserved || !extraPreserved || !zeroCounts {
		t.Fatalf("current unknown, extra node, or zero counts were not preserved: missing=%v extra=%v counts=%v", missingPreserved, extraPreserved, zeroCounts)
	}
}

func TestHardwareRequestsAreConcurrentAndOutsideSQLTransactions(t *testing.T) {
	database := testutil.OpenIsolatedPostgreSQL(t)
	entered := make(chan string, 2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/cluster/resources":
			_, _ = io.WriteString(w, `{"data":[{"node":"pve1","status":"online","maxcpu":8},{"node":"pve2","status":"online","maxcpu":8}]}`)
		case "/api2/json/nodes/pve1/status", "/api2/json/nodes/pve2/status":
			entered <- r.URL.Path
			<-release
			_, _ = io.WriteString(w, `{"data":{"cpuinfo":{"model":"CPU"}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer func() { unblock(); server.Close() }()
	cfg := &config.App{
		Root: config.Root{Cluster: map[string]config.Cluster{"lab": {}}},
		Tokens: config.TokenFile{Cluster: map[string]config.ClusterToken{
			"lab": {Site: server.URL, Token: "root@pam!test=secret"},
		}},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := New(logger, database, cfg, pve.NewClient(logger, cfg.Tokens))
	done := make(chan error, 1)
	go func() { done <- worker.syncClusterNodes(t.Context(), "lab", cfg.Root.Cluster["lab"]) }()
	waitDone := func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(2 * time.Second):
			return errors.New("node sample collection did not stop")
		}
	}
	for range 2 {
		select {
		case <-entered:
		case <-time.After(time.Second):
			unblock()
			_ = waitDone()
			t.Fatal("node hardware requests were serialized")
		}
	}
	lockTx, err := database.BeginTx(t.Context(), nil)
	if err != nil {
		unblock()
		_ = waitDone()
		t.Fatal(err)
	}
	if _, err := lockTx.ExecContext(t.Context(), `LOCK TABLE cluster_node_samples IN ACCESS EXCLUSIVE MODE NOWAIT`); err != nil {
		_ = lockTx.Rollback()
		unblock()
		_ = waitDone()
		t.Fatalf("a PVE request ran while a SQL transaction held table locks: %v", err)
	}
	if err := lockTx.Rollback(); err != nil {
		unblock()
		_ = waitDone()
		t.Fatal(err)
	}
	unblock()
	if err := waitDone(); err != nil {
		t.Fatal(err)
	}
}

func TestHardwareRequestUsesItsDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.TokenFile{Cluster: map[string]config.ClusterToken{
		"lab": {Site: server.URL, Token: "root@pam!test=secret"},
	}}
	worker := New(logger, nil, &config.App{}, pve.NewClient(logger, cfg))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan string, 1)
	go func() {
		result <- worker.cachedCPUModel(ctx, "lab", "pve-slow", time.Now().UTC(), 50*time.Millisecond)
	}()
	select {
	case model := <-result:
		if model != "" {
			t.Fatalf("timed-out hardware request returned model %q", model)
		}
	case <-time.After(time.Second):
		cancel()
		<-result
		t.Fatal("hardware request did not stop at its deadline")
	}
}

func TestSlowClusterDoesNotDelayHealthySnapshotOrReenter(t *testing.T) {
	slowCalls := make(chan struct{}, 2)
	var slowRequestCount atomic.Int32
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		slowRequestCount.Add(1)
		slowCalls <- struct{}{}
		<-release
		_, _ = io.WriteString(w, `{"data":[]}`)
	}))
	defer slow.Close()
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[]}`)
	}))
	defer healthy.Close()
	defer unblock()
	cfg := &config.App{
		Root: config.Root{Cluster: map[string]config.Cluster{
			"a-slow": {}, "z-healthy": {},
		}},
		Tokens: config.TokenFile{Cluster: map[string]config.ClusterToken{
			"a-slow":    {Site: slow.URL, Token: "root@pam!test=secret"},
			"z-healthy": {Site: healthy.URL, Token: "root@pam!test=secret"},
		}},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := New(logger, testutil.OpenIsolatedPostgreSQL(t), cfg, pve.NewClient(logger, cfg.Tokens))
	firstDone := make(chan error, 1)
	go func() { firstDone <- worker.syncNodeSamples(t.Context()) }()
	select {
	case <-slowCalls:
	case <-time.After(time.Second):
		unblock()
		<-firstDone
		t.Fatal("slow cluster was not requested")
	}
	deadline := time.Now().Add(time.Second)
	for {
		var sampledAt sql.NullTime
		err := worker.db.QueryRow(`SELECT nodes_at FROM cluster_overview_state WHERE cluster_key='z-healthy'`).Scan(&sampledAt)
		if err == nil && sampledAt.Valid {
			break
		}
		if time.Now().After(deadline) {
			unblock()
			<-firstDone
			t.Fatalf("healthy cluster waited for the slow cluster: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	secondDone := make(chan error, 1)
	secondStarted := make(chan struct{})
	go func() {
		close(secondStarted)
		secondDone <- worker.syncNodeSamples(t.Context())
	}()
	<-secondStarted
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		unblock()
		<-firstDone
		<-secondDone
		t.Fatal("overlapping node collection did not return immediately")
	}
	if got := slowRequestCount.Load(); got != 1 {
		t.Fatalf("overlapping collection issued another slow request: calls=%d", got)
	}
	unblock()
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if got := slowRequestCount.Load(); got != 1 {
		t.Fatalf("slow request count changed after collection finished: calls=%d", got)
	}
}

func TestInventoryNodesReusesOnlyFreshExactOnlineSamples(t *testing.T) {
	database := testutil.OpenIsolatedPostgreSQL(t)
	now := time.Now().UTC()
	if _, err := database.Exec(`INSERT INTO cluster_overview_state(cluster_key,nodes_at) VALUES('lab',$1)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
		INSERT INTO cluster_node_samples(cluster_key,node,status,cpu_ratio,mem_used,mem_total,recorded_at) VALUES
			('lab','pve-good','online',0.9,900,1000,$2),
			('lab','pve-good','online',0.25,100,200,$1),
			('lab','pve-offline','offline',NULL,NULL,NULL,$1)
	`, now, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	worker := &Worker{
		db: database,
		config: &config.App{Root: config.Root{Cluster: map[string]config.Cluster{
			"lab": {CPU: map[string]config.CPUClass{"any": {Node: []string{"pve-good", "pve-offline"}}}},
		}}},
	}
	if err := worker.syncNodeMetrics(t.Context()); err == nil {
		t.Fatal("offline node must fail the legacy nodes step")
	}
	var valid bool
	if err := database.QueryRow(`
		SELECT count(*)=1 AND min(node)='pve-good' AND min(cpu_ratio)=0.25 AND min(mem_ratio)=0.5 FROM node_metrics
	`).Scan(&valid); err != nil || !valid {
		t.Fatalf("legacy nodes step did not reuse the current healthy sample: %v", err)
	}
	stale := now.Add(-legacyNodeSampleFreshFor - time.Second)
	if _, err := database.Exec(`UPDATE cluster_overview_state SET nodes_at=$1 WHERE cluster_key='lab'`, stale); err != nil {
		t.Fatal(err)
	}
	if err := worker.syncNodeMetrics(t.Context()); err == nil {
		t.Fatal("stale node samples must fail the legacy nodes step")
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM node_metrics`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("stale or non-current samples changed legacy metrics: count=%d err=%v", count, err)
	}
}

func TestClusterOverviewRetention(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	old := now.Add(-8 * 24 * time.Hour)
	recent := now.Add(-time.Hour)
	worker := &Worker{
		db: testutil.OpenIsolatedPostgreSQL(t),
		config: &config.App{Root: config.Root{Cluster: map[string]config.Cluster{
			"lab": {},
		}}},
	}
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{
			`INSERT INTO cluster_node_samples(cluster_key,node,status,recorded_at) VALUES
				('lab','pve-old','unknown',$1),('lab','pve-recent','unknown',$2)`,
			[]any{old, recent},
		},
		{
			`INSERT INTO cluster_storage_samples(cluster_key,storage_key,shared,recorded_at) VALUES
				('lab','old',false,$1),('lab','recent',false,$2)`,
			[]any{old, recent},
		},
		{
			`INSERT INTO node_metrics(cluster_key,node,cpu_ratio,mem_ratio,recorded_at,created_at) VALUES
				('lab','pve-old',0,0,$1,$1),
				('lab','pve-recent',0.25,0.5,$2,$2),
				('lab','pve-unknown',0.25,0.5,'unknown-format',$2),
				('lab','pve-empty',0.25,0.5,'',$2)`,
			[]any{old.Format(time.RFC3339Nano), recent.Format(time.RFC3339Nano)},
		},
		{
			`INSERT INTO cluster_node_vm_counts(cluster_key,node,vm_count,recorded_at) VALUES
				('lab','pve-old',1,$1),('lab','pve-recent',2,$2),
				('retired','pve-old',3,$1),('retired-recent','pve-fresh',4,$2)`,
			[]any{old, recent},
		},
		{
			`INSERT INTO cluster_overview_state(cluster_key,nodes_at,storage_at,vms_at) VALUES
				('lab',$1,NULL,$1),
				('retired',$1,$1,$1),
				('retired-null',NULL,NULL,NULL),
				('retired-recent',$1,$2,$1)`,
			[]any{old, recent},
		},
	} {
		if _, err := worker.db.Exec(statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := worker.deleteOldOverviewSamples(t.Context(), now.Add(-clusterSampleRetention)); err != nil {
		t.Fatal(err)
	}
	for name, query := range map[string]string{
		"node samples":    `SELECT count(*)=1 AND min(node)='pve-recent' FROM cluster_node_samples`,
		"storage samples": `SELECT count(*)=1 AND min(storage_key)='recent' FROM cluster_storage_samples`,
		"legacy samples":  `SELECT count(*)=3 AND count(*) FILTER(WHERE node='pve-old')=0 FROM node_metrics`,
		"VM counts":       `SELECT count(*)=2 AND count(*) FILTER(WHERE recorded_at<$1)=0 FROM cluster_node_vm_counts`,
	} {
		var valid bool
		var err error
		if name == "VM counts" {
			err = worker.db.QueryRow(query, old).Scan(&valid)
		} else {
			err = worker.db.QueryRow(query).Scan(&valid)
		}
		if err != nil || !valid {
			t.Fatalf("retention mismatch for %s: valid=%v err=%v", name, valid, err)
		}
	}
	var statesValid bool
	if err := worker.db.QueryRow(`
		SELECT count(*)=2
			AND count(*) FILTER(WHERE cluster_key IN ('lab','retired-recent'))=2
			AND count(*) FILTER(WHERE cluster_key IN ('retired','retired-null'))=0
		FROM cluster_overview_state
	`).Scan(&statesValid); err != nil || !statesValid {
		t.Fatalf("active or recently sampled retired state was removed incorrectly: valid=%v err=%v", statesValid, err)
	}
}
