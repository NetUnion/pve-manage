package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	dbstore "github.com/NetUnion/pve-manage/internal/db"
	"github.com/NetUnion/pve-manage/internal/pve"
	"github.com/NetUnion/pve-manage/internal/testutil"
)

func TestInventoryPreservesAttempts(t *testing.T) {
	ctx := t.Context()
	w := &Worker{db: testutil.OpenIsolatedPostgreSQL(t), config: &config.App{}}
	id, created, err := dbstore.QueueInventory(ctx, w.db, "admin")
	if err != nil || !created {
		t.Fatal(err, created)
	}
	if err := w.markMaintenanceTaskRunning(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := w.finishMaintenance(ctx, id, map[string]string{"templates": "failed"}, errors.New("fake timeout")); err != nil {
		t.Fatal(err)
	}
	if _, created, err := dbstore.QueueInventory(ctx, w.db, "admin"); err != nil || created {
		t.Fatal("unexpected immediate retry", err)
	}
	if _, err := w.db.Exec("UPDATE maintenance_tasks SET finished_at=$1 WHERE id=$2", time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano), id); err != nil {
		t.Fatal(err)
	}
	if err := w.syncMaintenance(ctx); err != nil {
		t.Fatal(err)
	}
	var success, failure int
	if err := w.db.QueryRow(`SELECT count(*) FILTER (WHERE status='done' AND payload_json::jsonb->'steps'->>'metrics'='done'),count(*) FILTER (WHERE status='failed' AND payload_json::jsonb->>'requested_by'='admin') FROM maintenance_tasks`).Scan(&success, &failure); err != nil || success != 1 || failure != 1 {
		t.Fatal(err, success, failure)
	}
}

func TestBlockedInventoryDoesNotBlockVMQueue(t *testing.T) {
	w, task := queuedDeletion(t, `{"immediate":true}`)
	w.logger = slog.Default()
	w.config = &config.App{}
	w.deletion = &deletionProbe{before: func() {}, after: func() {}}
	ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
	defer cancel()
	gate, err := w.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if _, err := gate.Exec("LOCK TABLE vm_request_keys IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	defer func() { cancel(); <-done }()
	for {
		var ready bool
		if err := w.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM vm_tasks WHERE id=$1 AND status='done') AND EXISTS(SELECT FROM maintenance_tasks WHERE status='running')`, task.TaskID).Scan(&ready); err != nil {
			t.Fatal(err)
		}
		if ready {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// No PVE client is installed: neither path should request a VM config.
func TestInventoryIgnoresManagedAndConcurrentlyDeletedVMs(t *testing.T) {
	w, task := queuedDeletion(t, `{}`)
	start := time.Now().UTC().Add(-time.Second).Format(time.RFC3339Nano)
	item := pve.Resource{VMID: task.VM.VMID, Type: "qemu", Node: "test"}
	if err := w.upsertUnmanagedVM(t.Context(), task.VM.ClusterKey, item, start); err != nil {
		t.Fatal(err)
	}
	if _, err := w.db.Exec("UPDATE vms SET deleted_at=$1 WHERE id=$2", timestamp(), task.VM.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.upsertUnmanagedVM(t.Context(), task.VM.ClusterKey, item, start); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.db.QueryRow("SELECT COUNT(*) FROM vms WHERE deleted_at IS NULL").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestLeaderCanCheckDeletionDuringWritesAndPings(t *testing.T) {
	w, task := queuedDeletion(t, `{}`)
	ctx := t.Context()
	leader, err := w.acquireLeadership(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer discardLeader(leader)
	w.leader = leader
	if err := w.markTaskRunning(ctx, task); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 3)
	for _, operation := range []func() error{
		func() error { return w.checkDeletion(ctx, task.VM, task.TaskID, false) },
		func() error {
			_, err := w.control().ExecContext(ctx, "UPDATE maintenance_tasks SET status='pending' WHERE false")
			return err
		},
		func() error { return leader.ping(ctx) },
	} {
		go func() {
			for range 100 {
				if err := operation(); err != nil {
					results <- err
					return
				}
			}
			results <- nil
		}()
	}
	for range 3 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}
