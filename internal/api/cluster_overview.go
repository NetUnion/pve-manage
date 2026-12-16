package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
)

const (
	clusterOverviewMinuteBucket = "1 minute"
	clusterOverviewFineBucket   = "5 minutes"
	clusterOverviewWideBucket   = "30 minutes"
	clusterOverviewVMStaleAfter = 3 * time.Minute
)

type clusterOverviewResponse struct {
	Clusters []clusterOverviewCluster `json:"clusters"`
}

type clusterOverviewCluster struct {
	Key       string                   `json:"key"`
	Name      string                   `json:"name"`
	NodesAt   *string                  `json:"nodes_at"`
	StorageAt *string                  `json:"storage_at"`
	Nodes     []clusterOverviewNode    `json:"nodes"`
	Storages  []clusterOverviewStorage `json:"storages"`
}

type clusterOverviewNode struct {
	Name         string                     `json:"name"`
	Status       string                     `json:"status"`
	CPUModel     *string                    `json:"cpu_model"`
	CPUs         *int                       `json:"cpus"`
	CPURatio     *float64                   `json:"cpu_ratio"`
	MemUsed      *int64                     `json:"mem_used"`
	MemTotal     *int64                     `json:"mem_total"`
	VMCount      *int                       `json:"vm_count"`
	AllocatedCPU *int                       `json:"allocated_cpu"`
	AllocatedMem *int64                     `json:"allocated_mem"`
	History      []clusterOverviewNodePoint `json:"history"`
}

type clusterOverviewNodePoint struct {
	At       string   `json:"at"`
	CPURatio *float64 `json:"cpu_ratio"`
	MemRatio *float64 `json:"mem_ratio"`
}

type clusterOverviewStorage struct {
	Key            string                        `json:"key"`
	Name           string                        `json:"name"`
	Type           string                        `json:"type"`
	Shared         bool                          `json:"shared"`
	Configured     bool                          `json:"configured"`
	Nodes          []string                      `json:"nodes"`
	AvailableNodes []string                      `json:"available_nodes"`
	Used           *int64                        `json:"used"`
	Total          *int64                        `json:"total"`
	History        []clusterOverviewStoragePoint `json:"history"`
}

type clusterOverviewStoragePoint struct {
	At        string   `json:"at"`
	UsedRatio *float64 `json:"used_ratio"`
}

type overviewClusterState struct {
	nodesAt   sql.NullTime
	storageAt sql.NullTime
}

type overviewNodeKey struct {
	cluster string
	node    string
}

type overviewStorageKey struct {
	cluster string
	storage string
	node    string
}

type overviewObjectLocation struct {
	cluster int
	item    int
}

func (s *Server) handleClusterOverview(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		s.jsonError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	window, bucket, ok := clusterOverviewRange(r.URL.Query().Get("range"))
	if !ok {
		s.jsonError(w, http.StatusBadRequest, "invalid range")
		return
	}
	response, err := s.loadClusterOverview(r.Context(), user.IsAdmin, window, bucket)
	if err != nil {
		s.logger.ErrorContext(r.Context(), "load cluster overview", "error", err)
		s.jsonError(w, http.StatusInternalServerError, "cluster overview unavailable")
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func clusterOverviewRange(value string) (time.Duration, string, bool) {
	switch value {
	case "", "24h":
		return 24 * time.Hour, clusterOverviewFineBucket, true
	case "1h":
		return time.Hour, clusterOverviewMinuteBucket, true
	case "6h":
		return 6 * time.Hour, clusterOverviewFineBucket, true
	case "7d":
		return 7 * 24 * time.Hour, clusterOverviewWideBucket, true
	default:
		return 0, "", false
	}
}

func (s *Server) loadClusterOverview(ctx context.Context, includeUnconfigured bool, window time.Duration, bucket string) (clusterOverviewResponse, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	defer tx.Rollback()

	response := clusterOverviewResponse{Clusters: make([]clusterOverviewCluster, 0, len(s.config.Root.Cluster))}
	clusterIndexes := make(map[string]int, len(s.config.Root.Cluster))
	clusterKeys := make([]string, 0, len(s.config.Root.Cluster))
	for key := range s.config.Root.Cluster {
		clusterKeys = append(clusterKeys, key)
	}
	sort.Strings(clusterKeys)
	nodeLocations := make(map[overviewNodeKey]overviewObjectLocation)
	for _, key := range clusterKeys {
		cluster := s.config.Root.Cluster[key]
		clusterIndexes[key] = len(response.Clusters)
		item := clusterOverviewCluster{
			Key: key, Name: cluster.Name,
			Nodes:    make([]clusterOverviewNode, 0, len(cluster.CPU)),
			Storages: make([]clusterOverviewStorage, 0),
		}
		response.Clusters = append(response.Clusters, item)
		clusterIndex := clusterIndexes[key]
		for _, node := range overviewClusterNodes(cluster) {
			location := overviewObjectLocation{cluster: clusterIndex, item: len(response.Clusters[clusterIndex].Nodes)}
			nodeLocations[overviewNodeKey{cluster: key, node: node}] = location
			response.Clusters[clusterIndex].Nodes = append(response.Clusters[clusterIndex].Nodes, clusterOverviewNode{
				Name: node, Status: "unknown", History: make([]clusterOverviewNodePoint, 0),
			})
		}
	}
	states := make(map[string]overviewClusterState)
	rows, err := tx.QueryContext(ctx, `SELECT cluster_key,nodes_at,storage_at FROM cluster_overview_state`)
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	for rows.Next() {
		var key string
		var state overviewClusterState
		if err := rows.Scan(&key, &state.nodesAt, &state.storageAt); err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		states[key] = state
	}
	if err := closeOverviewRows(rows); err != nil {
		return clusterOverviewResponse{}, err
	}
	for key, state := range states {
		index, ok := clusterIndexes[key]
		if !ok {
			continue
		}
		response.Clusters[index].NodesAt = overviewTimePointer(state.nodesAt)
		response.Clusters[index].StorageAt = overviewTimePointer(state.storageAt)
	}

	rows, err = tx.QueryContext(ctx, `
		SELECT samples.cluster_key,samples.node,samples.status,samples.cpu_model,
			samples.cpus,samples.cpu_ratio,samples.mem_used,samples.mem_total
		FROM cluster_node_samples samples
		JOIN cluster_overview_state state
		  ON state.cluster_key=samples.cluster_key AND state.nodes_at=samples.recorded_at
		ORDER BY samples.cluster_key,samples.node
	`)
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	for rows.Next() {
		var key overviewNodeKey
		var status string
		var model *string
		var cpus *int
		var cpuRatio *float64
		var memUsed, memTotal *int64
		if err := rows.Scan(&key.cluster, &key.node, &status, &model, &cpus, &cpuRatio, &memUsed, &memTotal); err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		location, ok := nodeLocations[key]
		if !ok {
			clusterIndex, configured := clusterIndexes[key.cluster]
			if !configured {
				continue
			}
			location = overviewObjectLocation{cluster: clusterIndex, item: len(response.Clusters[clusterIndex].Nodes)}
			response.Clusters[clusterIndex].Nodes = append(response.Clusters[clusterIndex].Nodes, clusterOverviewNode{
				Name: key.node, History: make([]clusterOverviewNodePoint, 0),
			})
		}
		node := &response.Clusters[location.cluster].Nodes[location.item]
		node.Status, node.CPUModel, node.CPUs = status, model, cpus
		node.CPURatio, node.MemUsed, node.MemTotal = cpuRatio, memUsed, memTotal
	}
	if err := closeOverviewRows(rows); err != nil {
		return clusterOverviewResponse{}, err
	}
	// Configured nodes stay visible even when PVE omitted them. Newly discovered
	// PVE nodes are appended only from this exact successful cluster snapshot.
	nodeLocations = make(map[overviewNodeKey]overviewObjectLocation)
	for clusterIndex, cluster := range response.Clusters {
		nodes := cluster.Nodes
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })
		response.Clusters[clusterIndex].Nodes = nodes
		for item := range nodes {
			nodeLocations[overviewNodeKey{cluster: cluster.Key, node: nodes[item].Name}] = overviewObjectLocation{cluster: clusterIndex, item: item}
		}
	}

	now := time.Now().UTC()
	cutoff := now.Add(-window)
	rows, err = tx.QueryContext(ctx, `
		SELECT cluster_key,node,recorded_at,cpu_ratio,mem_used,mem_total
		FROM (
			SELECT cluster_key,node,recorded_at,cpu_ratio,mem_used,mem_total,
				ROW_NUMBER() OVER(
					PARTITION BY cluster_key,node,date_bin('`+bucket+`',recorded_at,TIMESTAMPTZ '2000-01-01')
					ORDER BY recorded_at DESC
				) AS bucket_row
			FROM cluster_node_samples WHERE recorded_at >= $1
		) samples WHERE bucket_row=1
		ORDER BY cluster_key,node,recorded_at
	`, cutoff)
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	for rows.Next() {
		var key overviewNodeKey
		var at time.Time
		var cpuRatio *float64
		var memUsed, memTotal *int64
		if err := rows.Scan(&key.cluster, &key.node, &at, &cpuRatio, &memUsed, &memTotal); err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		location, ok := nodeLocations[key]
		if !ok {
			continue
		}
		var memRatio *float64
		if memUsed != nil && memTotal != nil {
			memRatio = overviewRatio(float64(*memUsed), float64(*memTotal))
		}
		node := &response.Clusters[location.cluster].Nodes[location.item]
		node.History = append(node.History, clusterOverviewNodePoint{
			At: formatOverviewTime(at), CPURatio: cpuRatio, MemRatio: memRatio,
		})
	}
	if err := closeOverviewRows(rows); err != nil {
		return clusterOverviewResponse{}, err
	}

	rows, err = tx.QueryContext(ctx, `
		SELECT counts.cluster_key,counts.node,counts.vm_count
		FROM cluster_node_vm_counts counts
		JOIN cluster_overview_state state
		  ON state.cluster_key=counts.cluster_key
		 AND state.vms_at=counts.recorded_at AND state.vms_at>=$1
	`, now.Add(-clusterOverviewVMStaleAfter))
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	for rows.Next() {
		var key overviewNodeKey
		var count int
		if err := rows.Scan(&key.cluster, &key.node, &count); err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		if location, ok := nodeLocations[key]; ok {
			response.Clusters[location.cluster].Nodes[location.item].VMCount = &count
		}
	}
	if err := closeOverviewRows(rows); err != nil {
		return clusterOverviewResponse{}, err
	}

	for _, key := range clusterKeys {
		clusterIndex := clusterIndexes[key]
		nodes := response.Clusters[clusterIndex].Nodes
		for i := range nodes {
			cpu, memoryGB, err := s.nodeStaticAllocation(ctx, tx, key, nodes[i].Name)
			if err != nil {
				return clusterOverviewResponse{}, err
			}
			memory := int64(memoryGB) * 1024 * 1024 * 1024
			nodes[i].AllocatedCPU = &cpu
			nodes[i].AllocatedMem = &memory
		}
		response.Clusters[clusterIndex].Nodes = nodes
	}

	storageLocations := make(map[overviewStorageKey]overviewObjectLocation)
	rows, err = tx.QueryContext(ctx, `
		SELECT samples.cluster_key,samples.storage_key,samples.identity_node,samples.storage_type,
			samples.shared,samples.nodes_json,samples.available_nodes_json,samples.used,samples.total
		FROM cluster_storage_samples samples
		JOIN cluster_overview_state state
		  ON state.cluster_key=samples.cluster_key AND state.storage_at=samples.recorded_at
		ORDER BY samples.cluster_key,samples.storage_key,samples.identity_node
	`)
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	for rows.Next() {
		var key overviewStorageKey
		var storageType string
		var shared bool
		var nodesJSON, availableJSON string
		var used, total *int64
		if err := rows.Scan(&key.cluster, &key.storage, &key.node, &storageType, &shared, &nodesJSON, &availableJSON, &used, &total); err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		clusterIndex, ok := clusterIndexes[key.cluster]
		if !ok {
			continue
		}
		cluster := s.config.Root.Cluster[key.cluster]
		storageConfig, configured := cluster.Storage[key.storage]
		if !configured && !includeUnconfigured {
			continue
		}
		nodes, err := overviewStringArray(nodesJSON)
		if err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		available, err := overviewStringArray(availableJSON)
		if err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		if !shared {
			nodes = []string{key.node}
		}
		if configured {
			if len(storageConfig.Node) != 0 {
				if shared {
					nodes = overviewUniqueStrings(storageConfig.Node)
				} else if !storageConfig.AvailableOn(key.node) {
					continue
				}
			} else if visible := overviewClusterNodes(cluster); len(visible) != 0 {
				nodes = overviewIntersection(nodes, visible)
				if !shared && len(nodes) == 0 {
					continue
				}
			}
		}
		available = overviewIntersection(available, nodes)
		name := key.storage
		if configured {
			name = storageConfig.Name
		}
		location := overviewObjectLocation{cluster: clusterIndex, item: len(response.Clusters[clusterIndex].Storages)}
		storageLocations[key] = location
		response.Clusters[clusterIndex].Storages = append(response.Clusters[clusterIndex].Storages, clusterOverviewStorage{
			Key: key.storage, Name: name, Type: storageType, Shared: shared, Configured: configured,
			Nodes: nodes, AvailableNodes: available, Used: used, Total: total,
			History: make([]clusterOverviewStoragePoint, 0),
		})
	}
	if err := closeOverviewRows(rows); err != nil {
		return clusterOverviewResponse{}, err
	}

	rows, err = tx.QueryContext(ctx, `
		SELECT cluster_key,storage_key,identity_node,recorded_at,used,total
		FROM (
			SELECT cluster_key,storage_key,identity_node,recorded_at,used,total,
				ROW_NUMBER() OVER(
					PARTITION BY cluster_key,storage_key,identity_node,date_bin('`+bucket+`',recorded_at,TIMESTAMPTZ '2000-01-01')
					ORDER BY recorded_at DESC
				) AS bucket_row
			FROM cluster_storage_samples WHERE recorded_at >= $1
		) samples WHERE bucket_row=1
		ORDER BY cluster_key,storage_key,identity_node,recorded_at
	`, cutoff)
	if err != nil {
		return clusterOverviewResponse{}, err
	}
	for rows.Next() {
		var key overviewStorageKey
		var at time.Time
		var used, total *int64
		if err := rows.Scan(&key.cluster, &key.storage, &key.node, &at, &used, &total); err != nil {
			rows.Close()
			return clusterOverviewResponse{}, err
		}
		location, ok := storageLocations[key]
		if !ok {
			continue
		}
		var ratio *float64
		if used != nil && total != nil {
			ratio = overviewRatio(float64(*used), float64(*total))
		}
		storage := &response.Clusters[location.cluster].Storages[location.item]
		storage.History = append(storage.History, clusterOverviewStoragePoint{At: formatOverviewTime(at), UsedRatio: ratio})
	}
	if err := closeOverviewRows(rows); err != nil {
		return clusterOverviewResponse{}, err
	}
	if err := tx.Commit(); err != nil {
		return clusterOverviewResponse{}, err
	}
	return response, nil
}

func closeOverviewRows(rows *sql.Rows) error {
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	return rows.Close()
}

func overviewTimePointer(value sql.NullTime) *string {
	if !value.Valid {
		return nil
	}
	formatted := formatOverviewTime(value.Time)
	return &formatted
}

func formatOverviewTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func overviewRatio(used, total float64) *float64 {
	if used < 0 || total <= 0 || math.IsNaN(used) || math.IsNaN(total) || math.IsInf(used, 0) || math.IsInf(total, 0) {
		return nil
	}
	ratio := math.Min(1, used/total)
	return &ratio
}

func overviewClusterNodes(cluster config.Cluster) []string {
	unique := make(map[string]struct{})
	for _, cpu := range cluster.CPU {
		for _, node := range cpu.Node {
			if node = strings.TrimSpace(node); node != "" {
				unique[node] = struct{}{}
			}
		}
	}
	result := make([]string, 0, len(unique))
	for node := range unique {
		result = append(result, node)
	}
	sort.Strings(result)
	return result
}

func overviewUniqueStrings(values []string) []string {
	unique := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			unique[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(unique))
	for value := range unique {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func overviewIntersection(values, allowed []string) []string {
	set := make(map[string]struct{}, len(allowed))
	for _, value := range allowed {
		set[value] = struct{}{}
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, ok := set[value]; !ok {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func overviewStringArray(raw string) ([]string, error) {
	values := make([]string, 0)
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, err
	}
	return overviewUniqueStrings(values), nil
}
