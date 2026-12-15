package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/model"
	"github.com/NetUnion/pve-manage/internal/testutil"
)

func performanceDatabase(tb testing.TB) *sql.DB {
	tb.Helper()
	return testutil.OpenIsolatedPostgreSQL(tb)
}

func seedPerformanceVMs(ctx context.Context, b *testing.B, database *sql.DB, pointCount int) {
	b.Helper()
	if _, err := database.ExecContext(ctx, `TRUNCATE vms RESTART IDENTITY CASCADE`); err != nil {
		b.Fatal(err)
	}
	baseTime := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	points := make([]vmMetricPoint, pointCount)
	for i := range points {
		value := float64(i%100) / 10000
		points[i] = vmMetricPoint{
			Time:      baseTime.Add(time.Duration(i) * time.Minute).Format(time.RFC3339),
			CPU:       value,
			Memory:    value * 2,
			DiskRead:  value * 3,
			DiskWrite: value * 4,
			DiskIO:    value * 7,
			Network:   value * 5,
		}
	}
	metrics, err := json.Marshal(points)
	if err != nil {
		b.Fatal(err)
	}
	var metricsSamples, metricsCPU, metricsMemory, metricsDiskIO, metricsNetwork any
	if len(points) > 0 {
		var cpuSum, memorySum, diskIOSum, networkSum float64
		for _, point := range points {
			cpuSum += point.CPU
			memorySum += point.Memory
			diskIOSum += point.DiskIO
			networkSum += point.Network
		}
		count := float64(len(points))
		metricsSamples = len(points)
		metricsCPU = cpuSum / count
		metricsMemory = memorySum / count
		metricsDiskIO = diskIOSum / count
		metricsNetwork = networkSum / count
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO vms (
			owner_username, cluster_key, vmid, vmname, ip, password, sshkeys_json,
			shared_usernames_json, security_group_name, config_json, prefer_status_json,
			real_status_json, sync_state, created_at, updated_at, managed, metrics_json,
			metrics_samples, metrics_cpu, metrics_memory, metrics_disk_io, metrics_network
		) VALUES ($1, 'lab', $2, $3, '', 'secret', '[]', $4, '', '{}', '{}', '{}', 'ready', $5, $5, $6, $7, $8, $9, $10, $11, $12)
	`)
	if err != nil {
		b.Fatal(err)
	}
	defer stmt.Close()
	for i := range 77 {
		owner := "bob"
		shared := "[]"
		managed := 1
		switch {
		case i < 30:
			owner = "alice"
		case i < 40:
			shared = `["alice"]`
		case i >= 60:
			managed = 0
		}
		if _, err := stmt.ExecContext(ctx, owner, 1000+i, fmt.Sprintf("vm-%d", i), shared, baseTime.Format(time.RFC3339), managed, string(metrics), metricsSamples, metricsCPU, metricsMemory, metricsDiskIO, metricsNetwork); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
}

func BenchmarkVMList(b *testing.B) {
	database := performanceDatabase(b)
	seedPerformanceVMs(context.Background(), b, database, 2048)
	server := &Server{db: database}
	alice := &model.User{Username: "alice"}

	b.Run("user", func(b *testing.B) {
		var responseBytes int
		b.ResetTimer()
		for range b.N {
			items, err := server.listVMsForUser(context.Background(), alice)
			if err != nil {
				b.Fatal(err)
			}
			payload, err := json.Marshal(map[string]any{"items": items})
			if err != nil {
				b.Fatal(err)
			}
			responseBytes = len(payload)
			if len(items) != 40 {
				b.Fatalf("got %d visible VMs, want 40", len(items))
			}
		}
		b.ReportMetric(float64(responseBytes), "response_B")
	})
	b.Run("admin", func(b *testing.B) {
		var responseBytes int
		b.ResetTimer()
		for range b.N {
			items, err := server.listAllVMs(context.Background())
			if err != nil {
				b.Fatal(err)
			}
			payload, err := json.Marshal(map[string]any{"items": items})
			if err != nil {
				b.Fatal(err)
			}
			responseBytes = len(payload)
			if len(items) != 77 {
				b.Fatalf("got %d visible VMs, want 77", len(items))
			}
		}
		b.ReportMetric(float64(responseBytes), "response_B")
	})
	b.Run("admin_legacy", func(b *testing.B) {
		if _, err := database.ExecContext(context.Background(), `
			UPDATE vms
			SET metrics_samples = NULL, metrics_cpu = NULL, metrics_memory = NULL,
			    metrics_disk_io = NULL, metrics_network = NULL
		`); err != nil {
			b.Fatal(err)
		}
		var responseBytes int
		b.ResetTimer()
		for range b.N {
			items, err := server.listAllVMs(context.Background())
			if err != nil {
				b.Fatal(err)
			}
			payload, err := json.Marshal(map[string]any{"items": items})
			if err != nil {
				b.Fatal(err)
			}
			responseBytes = len(payload)
			if len(items) != 77 {
				b.Fatalf("got %d visible VMs, want 77", len(items))
			}
		}
		b.ReportMetric(float64(responseBytes), "response_B")
	})
}
