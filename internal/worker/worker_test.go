package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/testutil"
)

func TestVMTaskRetryDelay(t *testing.T) {
	tests := []struct {
		attemptCount int
		want         time.Duration
		ok           bool
	}{
		{attemptCount: 0, ok: false},
		{attemptCount: 1, want: time.Minute, ok: true},
		{attemptCount: 2, want: 2 * time.Minute, ok: true},
		{attemptCount: 3, want: 4 * time.Minute, ok: true},
		{attemptCount: 4, want: 8 * time.Minute, ok: true},
		{attemptCount: 5, want: 16 * time.Minute, ok: true},
		{attemptCount: 6, ok: false},
	}
	for _, test := range tests {
		got, ok := vmTaskRetryDelay(test.attemptCount)
		if ok != test.ok || got != test.want {
			t.Errorf("vmTaskRetryDelay(%d) = (%s, %t), want (%s, %t)", test.attemptCount, got, ok, test.want, test.ok)
		}
	}
}

func TestSummarizeVMMetricPoints(t *testing.T) {
	if _, ok := summarizeVMMetricPoints(nil); ok {
		t.Fatal("empty history should not produce a summary")
	}
	points := []vmMetricPoint{
		{CPU: 0.125, Memory: 0.5, DiskRead: 10, DiskWrite: 20, DiskIO: 0.5, Network: 1.25},
		{CPU: 0.25, Memory: 0.75, DiskRead: 1, DiskWrite: 1, DiskIO: 1.0, Network: 1.75},
		{CPU: 0.375, Memory: 1.0, DiskRead: 0, DiskWrite: 0, DiskIO: 1.5, Network: 2.25},
	}
	summary, ok := summarizeVMMetricPoints(points)
	if !ok {
		t.Fatal("non-empty history should produce a summary")
	}
	if summary.Samples != 3 {
		t.Fatalf("samples = %d, want 3", summary.Samples)
	}
	if summary.CPU != 0.25 {
		t.Fatalf("cpu = %v, want 0.25", summary.CPU)
	}
	if summary.Memory != 0.75 {
		t.Fatalf("memory = %v, want 0.75", summary.Memory)
	}
	if summary.DiskIO != 1.0 {
		t.Fatalf("disk_io = %v, want 1.0", summary.DiskIO)
	}
	if summary.Network != 1.75 {
		t.Fatalf("network = %v, want 1.75", summary.Network)
	}
}

func TestReplaceVMMetricsPersistsAndClearsSummary(t *testing.T) {
	database := testutil.OpenIsolatedPostgreSQL(t)
	ctx := context.Background()
	now := "2026-11-01T00:00:00Z"
	var vmID int64
	if err := database.QueryRowContext(ctx, `
		INSERT INTO vms (
			owner_username, cluster_key, vmid, vmname, ip, password, sshkeys_json,
			shared_usernames_json, security_group_name, config_json, prefer_status_json,
			real_status_json, sync_state, created_at, updated_at
		) VALUES ('alice', 'lab', 1000, 'vm', '', 'secret', '[]', '[]', '', '{}', '{}', '{}', 'ready', $1, $1)
		RETURNING id
	`, now).Scan(&vmID); err != nil {
		t.Fatal(err)
	}
	worker := &Worker{db: database}
	points := []vmMetricPoint{
		{Time: "2026-11-01T00:00:00Z", CPU: 0.25, Memory: 0.5, DiskRead: 0.125, DiskWrite: 0.25, DiskIO: 0.375, Network: 0.5},
		{Time: "2026-11-01T00:01:00Z", CPU: 0.75, Memory: 1.5, DiskRead: 0.25, DiskWrite: 0.375, DiskIO: 0.625, Network: 1},
	}
	if err := worker.replaceVMMetrics(ctx, vmID, points, now); err != nil {
		t.Fatal(err)
	}

	assertStored := func(wantRaw bool, wantSamples int, wantCPU, wantMemory, wantDiskIO, wantNetwork float64) {
		t.Helper()
		var raw string
		var samples sql.NullInt64
		var cpu, memory, diskIO, network sql.NullFloat64
		if err := database.QueryRowContext(ctx, `
			SELECT metrics_json, metrics_samples, metrics_cpu, metrics_memory, metrics_disk_io, metrics_network
			FROM vms WHERE id = $1
		`, vmID).Scan(&raw, &samples, &cpu, &memory, &diskIO, &network); err != nil {
			t.Fatal(err)
		}
		if wantRaw {
			var stored []vmMetricPoint
			if err := json.Unmarshal([]byte(raw), &stored); err != nil {
				t.Fatal(err)
			}
			if len(stored) != len(points) || stored[0] != points[0] || stored[1] != points[1] {
				t.Fatalf("stored history changed: %+v", stored)
			}
		} else if raw != "[]" {
			t.Fatalf("empty history = %q, want []", raw)
		}
		if samples.Valid != wantRaw || samples.Int64 != int64(wantSamples) || cpu.Valid != wantRaw || memory.Valid != wantRaw || diskIO.Valid != wantRaw || network.Valid != wantRaw {
			t.Fatalf("summary validity mismatch: samples=%+v cpu=%+v memory=%+v disk=%+v network=%+v", samples, cpu, memory, diskIO, network)
		}
		if wantRaw && (cpu.Float64 != wantCPU || memory.Float64 != wantMemory || diskIO.Float64 != wantDiskIO || network.Float64 != wantNetwork) {
			t.Fatalf("summary = (%v, %v, %v, %v), want (%v, %v, %v, %v)", cpu.Float64, memory.Float64, diskIO.Float64, network.Float64, wantCPU, wantMemory, wantDiskIO, wantNetwork)
		}
	}
	assertStored(true, 2, 0.5, 1, 0.5, 0.75)
	if err := worker.replaceVMMetrics(ctx, vmID, []vmMetricPoint{}, now); err != nil {
		t.Fatal(err)
	}
	assertStored(false, 0, 0, 0, 0, 0)
}

func TestVMTaskReady(t *testing.T) {
	now := time.Date(2026, time.July, 23, 8, 0, 0, 0, time.UTC)
	updatedAt := now.Add(-2 * time.Minute).Format(time.RFC3339Nano)

	if !vmTaskReady(vmTaskRow{Status: "pending"}, now) {
		t.Fatal("pending task should be ready immediately")
	}
	if !vmTaskReady(vmTaskRow{Status: "failed", AttemptCount: 1, UpdatedAt: updatedAt}, now) {
		t.Fatal("first retry should be ready after one minute")
	}
	if vmTaskReady(vmTaskRow{Status: "failed", AttemptCount: 3, UpdatedAt: updatedAt}, now) {
		t.Fatal("third retry should wait four minutes")
	}
	if vmTaskReady(vmTaskRow{Status: "failed", AttemptCount: 6, UpdatedAt: updatedAt}, now) {
		t.Fatal("task should not auto-retry after five retries")
	}
}
