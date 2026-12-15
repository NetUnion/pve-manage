package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

type delayedDeletion struct {
	*deletionProbe
	started, canceled, release chan struct{}
}

func (d *delayedDeletion) DeleteVM(ctx context.Context, _ string, _ string, _ int) error {
	close(d.started)
	<-ctx.Done()
	close(d.canceled)
	// Simulate a remote operation which returns success after local cancellation.
	<-d.release
	return nil
}

func TestRunLosesLeaderWhileDeleting(t *testing.T) {
	w, task := queuedDeletion(t, `{"immediate":true}`)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	at := timestamp()
	if _, err := w.db.Exec(`INSERT INTO maintenance_tasks(kind,payload_json,status,created_at,updated_at,finished_at) VALUES('inventory_scan','{}','done',$1,$1,$1)`, at); err != nil {
		t.Fatal(err)
	}
	d := &delayedDeletion{&deletionProbe{before: func() {}, after: func() {}}, make(chan struct{}), make(chan struct{}), make(chan struct{})}
	w.logger = slog.Default()
	w.deletion = d
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	defer func() {
		select {
		case <-d.release:
		default:
			close(d.release)
		}
	}()
	select {
	case <-d.started:
	case err := <-done:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// Only target the dedicated lock session of this disposable database.
	var killed bool
	if err := w.db.QueryRowContext(ctx, `SELECT pg_terminate_backend(pid) FROM pg_locks
 WHERE database=(SELECT oid FROM pg_database WHERE datname=current_database())
 AND locktype='advisory' AND classid=18276 AND objid=1 AND objsubid=2 AND granted`).Scan(&killed); err != nil || !killed {
		t.Fatal(err)
	}
	select {
	case <-d.canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("leader monitor did not cancel in-flight deletion")
	}
	conn, err := w.acquireLeadership(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer discardLeader(conn)
	replacement := *w
	replacement.leader = conn
	if _, _, err := replacement.recoverAbandonedRunningTasks(ctx); err != nil {
		t.Fatal(err)
	}
	tasks, err := replacement.pendingTasks(ctx)
	if err != nil || len(tasks) != 1 {
		t.Fatal(err, len(tasks))
	}
	if err := replacement.markTaskRunning(ctx, tasks[0]); err != nil {
		t.Fatal(err)
	}
	close(d.release)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var retained bool
	if err := w.db.QueryRow(`SELECT v.deleted_at IS NULL AND v.delete_started_at IS NOT NULL AND t.status='running' AND t.attempt_count=2 FROM vm_tasks t JOIN vms v ON v.id=t.vm_id WHERE t.id=$1`, task.TaskID).Scan(&retained); err != nil || !retained {
		t.Fatal("late result overwrote replacement or lost deletion barrier", err)
	}
}
