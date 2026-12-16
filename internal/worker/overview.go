package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	"github.com/NetUnion/pve-manage/internal/pve"
)

const (
	clusterNodeInterval           = 30 * time.Second
	clusterStorageInterval        = 60 * time.Second
	nodeHardwareInterval          = 10 * time.Minute
	clusterSampleRetention        = 7 * 24 * time.Hour
	clusterOverviewRequestTimeout = 10 * time.Second
	nodeHardwareRequestTimeout    = 3 * time.Second
	legacyNodeSampleFreshFor      = 90 * time.Second
)

type cachedNodeHardware struct {
	model     string
	checkedAt time.Time
}

// The overview loops share the leader's cancellation context but none of the
// queue sessions or inventory tasks. A slow PVE endpoint cannot hold up VM work.
func (w *Worker) runClusterOverview(ctx context.Context, ready chan<- struct{}) {
	if w.config == nil || w.pve == nil {
		if ready != nil {
			close(ready)
		}
		<-ctx.Done()
		return
	}
	w.collectOverviewNodes(ctx)
	// The first automatic/manual inventory keeps its original nodes step, but
	// must not judge that step before the initial node snapshot has finished.
	if ready != nil {
		close(ready)
	}
	w.collectOverviewStorageAndVMs(ctx)
	w.purgeOverviewSamples(ctx)

	nodes := time.NewTicker(clusterNodeInterval)
	storage := time.NewTicker(clusterStorageInterval)
	purge := time.NewTicker(time.Hour)
	defer nodes.Stop()
	defer storage.Stop()
	defer purge.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-nodes.C:
			w.collectOverviewNodes(ctx)
		case <-storage.C:
			w.collectOverviewStorageAndVMs(ctx)
		case <-purge.C:
			w.purgeOverviewSamples(ctx)
		}
	}
}

func (w *Worker) collectOverviewNodes(ctx context.Context) {
	if err := w.syncNodeSamples(ctx); err != nil && ctx.Err() == nil {
		w.logger.ErrorContext(ctx, "cluster overview node sync failed", "error", err)
	}
}

func (w *Worker) collectOverviewStorageAndVMs(ctx context.Context) {
	var pending sync.WaitGroup
	pending.Add(2)
	go func() {
		defer pending.Done()
		if err := w.syncStorageMetrics(ctx); err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cluster overview storage sync failed", "error", err)
		}
	}()
	go func() {
		defer pending.Done()
		if err := w.syncVMCounts(ctx); err != nil && ctx.Err() == nil {
			w.logger.ErrorContext(ctx, "cluster overview VM count sync failed", "error", err)
		}
	}()
	pending.Wait()
}

func (w *Worker) purgeOverviewSamples(ctx context.Context) {
	if err := w.deleteOldOverviewSamples(ctx, time.Now().UTC().Add(-clusterSampleRetention)); err != nil && ctx.Err() == nil {
		w.logger.WarnContext(ctx, "cluster overview retention failed", "error", err)
	}
}

// A skipped overlapping run keeps manual/test entry points from advancing the
// same snapshot out of order. The legacy inventory step only reads these rows.
func (w *Worker) syncNodeSamples(ctx context.Context) error {
	if !w.overviewNodesMu.TryLock() {
		return nil
	}
	defer w.overviewNodesMu.Unlock()
	return w.forEachOverviewCluster(ctx, "nodes", w.syncClusterNodes)
}

func (w *Worker) forEachOverviewCluster(ctx context.Context, kind string, collect func(context.Context, string, config.Cluster) error) error {
	keys := make([]string, 0, len(w.config.Root.Cluster))
	for key := range w.config.Root.Cluster {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	errs := make([]error, len(keys))
	var pending sync.WaitGroup
	for index, key := range keys {
		cluster := w.config.Root.Cluster[key]
		pending.Add(1)
		go func() {
			defer pending.Done()
			if err := ctx.Err(); err != nil {
				errs[index] = err
				return
			}
			if err := collect(ctx, key, cluster); err != nil {
				errs[index] = fmt.Errorf("cluster %s %s: %w", key, kind, err)
			}
		}()
	}
	pending.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.Join(errs...)
}

func (w *Worker) syncClusterNodes(ctx context.Context, clusterKey string, cluster config.Cluster) error {
	requestCtx, cancel := context.WithTimeout(ctx, clusterOverviewRequestTimeout)
	resources, err := w.pve.ListNodeResources(requestCtx, clusterKey)
	cancel()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	byNode := make(map[string]pve.NodeResource, len(resources))
	nodes := clusterNodes(cluster)
	for _, resource := range resources {
		if resource.Node == "" {
			continue
		}
		if _, exists := byNode[resource.Node]; !exists {
			byNode[resource.Node] = resource
			nodes = append(nodes, resource.Node)
		}
	}
	nodes = uniqueStrings(nodes)

	// Every hardware request starts before the database transaction. An
	// unresponsive node therefore cannot hold SQL locks or serialize its peers.
	models := make([]string, len(nodes))
	var pending sync.WaitGroup
	for index, node := range nodes {
		resource, found := byNode[node]
		if !found || !strings.EqualFold(resource.Status, "online") {
			models[index] = w.knownCPUModel(clusterKey, node)
			continue
		}
		pending.Add(1)
		go func() {
			defer pending.Done()
			models[index] = w.cachedCPUModel(ctx, clusterKey, node, now, nodeHardwareRequestTimeout)
		}()
	}
	pending.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for index, node := range nodes {
		resource, found := byNode[node]
		if err := insertNodeSample(ctx, tx, clusterKey, node, resource, found, models[index], now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO cluster_overview_state(cluster_key, nodes_at) VALUES($1, $2)
		ON CONFLICT(cluster_key) DO UPDATE SET nodes_at=EXCLUDED.nodes_at
	`, clusterKey, now); err != nil {
		return err
	}
	return tx.Commit()
}

func insertNodeSample(ctx context.Context, tx *sql.Tx, clusterKey, node string, resource pve.NodeResource, found bool, model string, now time.Time) error {
	status := "unknown"
	if found && strings.TrimSpace(resource.Status) != "" {
		status = resource.Status
	}
	online := found && strings.EqualFold(resource.Status, "online")
	var cpus *int
	var cpuRatio *float64
	var memUsed, memTotal *int64
	if online {
		if resource.MaxCPU != nil && *resource.MaxCPU >= 0 {
			value := *resource.MaxCPU
			cpus = &value
		}
		if resource.CPU != nil {
			cpuRatio = knownRatio(*resource.CPU, 1)
		}
		if resource.Mem != nil && *resource.Mem >= 0 {
			value := *resource.Mem
			memUsed = &value
		}
		if resource.MaxMem != nil && *resource.MaxMem >= 0 {
			value := *resource.MaxMem
			memTotal = &value
		}
	}
	var cpuModel any
	if model != "" {
		cpuModel = model
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO cluster_node_samples(
			cluster_key, node, status, cpu_model, cpus, cpu_ratio, mem_used, mem_total, recorded_at
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT(cluster_key,node,recorded_at) DO UPDATE SET
			status=EXCLUDED.status, cpu_model=EXCLUDED.cpu_model, cpus=EXCLUDED.cpus,
			cpu_ratio=EXCLUDED.cpu_ratio, mem_used=EXCLUDED.mem_used, mem_total=EXCLUDED.mem_total
	`, clusterKey, node, status, cpuModel, cpus, cpuRatio, memUsed, memTotal, now)
	return err
}

// /nodes/{node}/status is only needed for the model. Its nested memory and
// cpuinfo fields are decoded by pve.NodeStatus, while live metrics use the flat
// cluster/resources response above.
func (w *Worker) knownCPUModel(clusterKey, node string) string {
	w.overviewHardwareMu.Lock()
	defer w.overviewHardwareMu.Unlock()
	return w.overviewHardware[clusterKey+"\x00"+node].model
}

func (w *Worker) cachedCPUModel(ctx context.Context, clusterKey, node string, now time.Time, timeout time.Duration) string {
	key := clusterKey + "\x00" + node
	w.overviewHardwareMu.Lock()
	cached := w.overviewHardware[key]
	fresh := !cached.checkedAt.IsZero() && now.Sub(cached.checkedAt) < nodeHardwareInterval
	model := cached.model
	w.overviewHardwareMu.Unlock()
	if fresh {
		return model
	}

	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	status, err := w.pve.GetNodeStatus(requestCtx, clusterKey, node)
	cancel()
	if err == nil {
		model = strings.TrimSpace(status.CPUInfo.Model)
	} else if w.logger != nil {
		w.logger.WarnContext(ctx, "node CPU model refresh failed", "cluster", clusterKey, "node", node, "error", err)
	}
	w.overviewHardwareMu.Lock()
	if w.overviewHardware == nil {
		w.overviewHardware = make(map[string]cachedNodeHardware)
	}
	cached = w.overviewHardware[key]
	cached.checkedAt = now
	cached.model = model
	w.overviewHardware[key] = cached
	w.overviewHardwareMu.Unlock()
	return model
}

func knownRatio(used, total float64) *float64 {
	if total <= 0 || used < 0 || math.IsNaN(used) || math.IsInf(used, 0) || math.IsNaN(total) || math.IsInf(total, 0) {
		return nil
	}
	ratio := math.Min(1, used/total)
	return &ratio
}

type storageSample struct {
	storageKey     string
	identityNode   string
	storageType    string
	shared         bool
	nodes          []string
	availableNodes []string
	used           *int64
	total          *int64
}

type storageSampleBuilder struct {
	storageSample
	availableSet map[string]struct{}
	nodeSet      map[string]struct{}
	metricsSet   bool
	metricsScore int
}

func (w *Worker) syncStorageMetrics(ctx context.Context) error {
	return w.forEachOverviewCluster(ctx, "storage", w.syncClusterStorage)
}

func (w *Worker) syncClusterStorage(ctx context.Context, clusterKey string, cluster config.Cluster) error {
	requestCtx, cancel := context.WithTimeout(ctx, clusterOverviewRequestTimeout)
	resources, err := w.pve.ListStorageResources(requestCtx, clusterKey)
	cancel()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	samples := aggregateStorageSamples(resources, cluster)
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, sample := range samples {
		nodes, _ := json.Marshal(sample.nodes)
		available, _ := json.Marshal(sample.availableNodes)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO cluster_storage_samples(
				cluster_key, storage_key, identity_node, storage_type, shared,
				nodes_json, available_nodes_json, used, total, recorded_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT(cluster_key,storage_key,identity_node,recorded_at) DO UPDATE SET
				storage_type=EXCLUDED.storage_type, shared=EXCLUDED.shared,
				nodes_json=EXCLUDED.nodes_json, available_nodes_json=EXCLUDED.available_nodes_json,
				used=EXCLUDED.used, total=EXCLUDED.total
		`, clusterKey, sample.storageKey, sample.identityNode, sample.storageType,
			sample.shared, string(nodes), string(available), sample.used, sample.total, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO cluster_overview_state(cluster_key, storage_at) VALUES($1, $2)
		ON CONFLICT(cluster_key) DO UPDATE SET storage_at=EXCLUDED.storage_at
	`, clusterKey, now); err != nil {
		return err
	}
	return tx.Commit()
}

func aggregateStorageSamples(resources []pve.StorageResource, cluster config.Cluster) []storageSample {
	sort.Slice(resources, func(i, j int) bool {
		if resources[i].Storage != resources[j].Storage {
			return resources[i].Storage < resources[j].Storage
		}
		return resources[i].Node < resources[j].Node
	})
	visibleNodes := clusterNodes(cluster)
	builders := make(map[string]*storageSampleBuilder)
	for _, resource := range resources {
		if resource.Storage == "" {
			continue
		}
		storageConfig, configured := cluster.Storage[resource.Storage]
		if configured && !storageResourceVisible(resource.Node, storageConfig, visibleNodes) {
			continue
		}
		shared := resource.Shared != 0
		if !shared && resource.Node == "" {
			continue
		}
		identityNode := ""
		if !shared {
			identityNode = resource.Node
		}
		key := resource.Storage + "\x00" + identityNode
		builder := builders[key]
		if builder == nil {
			builder = &storageSampleBuilder{
				storageSample: storageSample{storageKey: resource.Storage, identityNode: identityNode, shared: shared},
				availableSet:  make(map[string]struct{}),
				nodeSet:       make(map[string]struct{}),
			}
			if shared && configured && len(storageConfig.Node) != 0 {
				for _, node := range storageConfig.Node {
					if node != "" {
						builder.nodeSet[node] = struct{}{}
					}
				}
			}
			builders[key] = builder
		}
		if builder.storageType == "" {
			builder.storageType = resource.PluginType
		}
		if resource.Node != "" {
			builder.nodeSet[resource.Node] = struct{}{}
			if strings.EqualFold(resource.Status, "available") {
				builder.availableSet[resource.Node] = struct{}{}
			}
		}
		score := storageMetricScore(resource)
		if !builder.metricsSet || score > builder.metricsScore {
			builder.metricsSet = true
			builder.metricsScore = score
			builder.used = nonnegativeInt64(resource.Used)
			builder.total = nonnegativeInt64(resource.Total)
		}
	}

	samples := make([]storageSample, 0, len(builders))
	for _, builder := range builders {
		builder.nodes = sortedSet(builder.nodeSet)
		builder.availableNodes = sortedSet(builder.availableSet)
		samples = append(samples, builder.storageSample)
	}
	sort.Slice(samples, func(i, j int) bool {
		if samples[i].storageKey != samples[j].storageKey {
			return samples[i].storageKey < samples[j].storageKey
		}
		return samples[i].identityNode < samples[j].identityNode
	})
	return samples
}

func storageResourceVisible(node string, storage config.StorageClass, visibleNodes []string) bool {
	if len(storage.Node) != 0 {
		return containsOverviewString(storage.Node, node)
	}
	return node == "" || len(visibleNodes) == 0 || containsOverviewString(visibleNodes, node)
}

func storageMetricScore(resource pve.StorageResource) int {
	score := 0
	if strings.EqualFold(resource.Status, "available") {
		score += 2
	}
	if resource.Used != nil && resource.Total != nil {
		score++
	}
	return score
}

func nonnegativeInt64(value *int64) *int64 {
	if value == nil || *value < 0 {
		return nil
	}
	copy := *value
	return &copy
}

func sortedSet(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func containsOverviewString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (w *Worker) syncVMCounts(ctx context.Context) error {
	return w.forEachOverviewCluster(ctx, "VM count", w.syncClusterVMCounts)
}

func (w *Worker) syncClusterVMCounts(ctx context.Context, clusterKey string, cluster config.Cluster) error {
	requestCtx, cancel := context.WithTimeout(ctx, clusterOverviewRequestTimeout)
	resources, err := w.pve.ListVMResources(requestCtx, clusterKey)
	cancel()
	if err != nil {
		return err
	}
	return w.replaceVMCounts(ctx, clusterKey, cluster, resources, time.Now().UTC())
}

func (w *Worker) replaceVMCounts(ctx context.Context, clusterKey string, cluster config.Cluster, resources []pve.Resource, now time.Time) error {
	byNode := make(map[string]map[int]struct{})
	nodes := make(map[string]struct{})
	for _, node := range clusterNodes(cluster) {
		nodes[node] = struct{}{}
	}
	for _, resource := range resources {
		if resource.Type != "qemu" || resource.Node == "" {
			continue
		}
		nodes[resource.Node] = struct{}{}
		ids := byNode[resource.Node]
		if ids == nil {
			ids = make(map[int]struct{})
			byNode[resource.Node] = ids
		}
		ids[resource.VMID] = struct{}{}
	}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT samples.node FROM cluster_node_samples samples
		JOIN cluster_overview_state state
		  ON state.cluster_key=samples.cluster_key AND state.nodes_at=samples.recorded_at
		WHERE samples.cluster_key=$1
	`, clusterKey)
	if err != nil {
		return err
	}
	for rows.Next() {
		var node string
		if err := rows.Scan(&node); err != nil {
			rows.Close()
			return err
		}
		nodes[node] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cluster_node_vm_counts WHERE cluster_key=$1`, clusterKey); err != nil {
		return err
	}
	for node := range nodes {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO cluster_node_vm_counts(cluster_key,node,vm_count,recorded_at)
			VALUES($1,$2,$3,$4)
		`, clusterKey, node, len(byNode[node]), now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO cluster_overview_state(cluster_key, vms_at) VALUES($1, $2)
		ON CONFLICT(cluster_key) DO UPDATE SET vms_at=EXCLUDED.vms_at
	`, clusterKey, now); err != nil {
		return err
	}
	return tx.Commit()
}

// syncNodeMetrics is the legacy ten-minute/manual inventory step. Reuse only a
// complete fresh online sample so this step never issues concurrent PVE calls.
type legacyNodeSample struct {
	status            string
	cpuRatio          sql.NullFloat64
	memUsed, memTotal sql.NullInt64
}

func (w *Worker) syncNodeMetrics(ctx context.Context) error {
	if len(w.config.Root.Cluster) == 0 {
		return nil
	}
	now := time.Now().UTC()
	rows, err := w.db.QueryContext(ctx, `
		SELECT samples.cluster_key,samples.node,samples.status,
			samples.cpu_ratio,samples.mem_used,samples.mem_total
		FROM cluster_node_samples samples
		JOIN cluster_overview_state state
		  ON state.cluster_key=samples.cluster_key AND state.nodes_at=samples.recorded_at
		WHERE samples.recorded_at >= $1
	`, now.Add(-legacyNodeSampleFreshFor))
	if err != nil {
		return err
	}
	samples := make(map[string]legacyNodeSample)
	for rows.Next() {
		var clusterKey, node string
		var sample legacyNodeSample
		if err := rows.Scan(&clusterKey, &node, &sample.status, &sample.cpuRatio, &sample.memUsed, &sample.memTotal); err != nil {
			rows.Close()
			return err
		}
		samples[clusterKey+"\x00"+node] = sample
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	var errs []error
	for clusterKey, cluster := range w.config.Root.Cluster {
		for _, node := range clusterNodes(cluster) {
			sample, ok := samples[clusterKey+"\x00"+node]
			if !ok || !strings.EqualFold(sample.status, "online") {
				errs = append(errs, fmt.Errorf("cluster %s node %s: no fresh online overview sample", clusterKey, node))
				continue
			}
			var memRatio *float64
			if sample.memUsed.Valid && sample.memTotal.Valid {
				memRatio = knownRatio(float64(sample.memUsed.Int64), float64(sample.memTotal.Int64))
			}
			if !sample.cpuRatio.Valid || memRatio == nil {
				errs = append(errs, fmt.Errorf("cluster %s node %s: fresh online overview sample is incomplete", clusterKey, node))
				continue
			}
			if err := w.recordNodeMetric(ctx, clusterKey, node, sample.cpuRatio.Float64, *memRatio, now.Format(time.RFC3339Nano)); err != nil {
				errs = append(errs, fmt.Errorf("cluster %s node %s: %w", clusterKey, node, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (w *Worker) recordNodeMetric(ctx context.Context, clusterKey, node string, cpuRatio, memRatio float64, now string) error {
	_, err := w.db.ExecContext(ctx, `
		INSERT INTO node_metrics(cluster_key, node, cpu_ratio, mem_ratio, recorded_at, created_at)
		VALUES($1,$2,$3,$4,$5,$6)
	`, clusterKey, node, cpuRatio, memRatio, now, now)
	return err
}

func (w *Worker) deleteOldOverviewSamples(ctx context.Context, cutoff time.Time) error {
	activeClusters := make([]string, 0)
	if w.config != nil {
		activeClusters = make([]string, 0, len(w.config.Root.Cluster))
		for key := range w.config.Root.Cluster {
			activeClusters = append(activeClusters, key)
		}
	}
	statements := []struct {
		name  string
		query string
		args  []any
	}{
		{name: "node samples", query: `DELETE FROM cluster_node_samples WHERE recorded_at < $1`, args: []any{cutoff}},
		{name: "storage samples", query: `DELETE FROM cluster_storage_samples WHERE recorded_at < $1`, args: []any{cutoff}},
		{
			name: "legacy node samples",
			query: `DELETE FROM node_metrics
				WHERE CASE WHEN pg_input_is_valid(recorded_at, 'timestamptz')
					THEN recorded_at::timestamptz < $1 ELSE FALSE END`,
			args: []any{cutoff},
		},
		{name: "node VM counts", query: `DELETE FROM cluster_node_vm_counts WHERE recorded_at < $1`, args: []any{cutoff}},
		{
			name: "retired cluster state",
			query: `DELETE FROM cluster_overview_state state
				WHERE NOT EXISTS (
					SELECT 1 FROM unnest($2::text[]) active(cluster_key)
					WHERE active.cluster_key=state.cluster_key
				)
				AND (state.nodes_at IS NULL OR state.nodes_at < $1)
				AND (state.storage_at IS NULL OR state.storage_at < $1)
				AND (state.vms_at IS NULL OR state.vms_at < $1)`,
			args: []any{cutoff, activeClusters},
		},
	}
	var errs []error
	for _, statement := range statements {
		if _, err := w.db.ExecContext(ctx, statement.query, statement.args...); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", statement.name, err))
		}
	}
	return errors.Join(errs...)
}
