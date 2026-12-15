package worker

import (
	"context"
	"errors"
	"github.com/NetUnion/pve-manage/internal/pve"
	"github.com/NetUnion/pve-manage/internal/testutil"
	"testing"
	"time"
)

type deletionProbe struct {
	deletionClient
	before, after               func()
	snapshots, backups, deletes int
}

func (p *deletionProbe) FindVMNode(context.Context, string, int) (string, bool, error) {
	return "node", true, nil
}
func (p *deletionProbe) ShutdownVM(context.Context, string, string, int) error {
	p.before()
	return nil
}
func (p *deletionProbe) ListVMSnapshots(context.Context, string, string, int) ([]pve.Snapshot, error) {
	p.after()
	return []pve.Snapshot{{Name: "old"}}, nil
}
func (p *deletionProbe) DeleteVMSnapshot(context.Context, string, string, int, string) error {
	p.snapshots++
	return nil
}
func (p *deletionProbe) ListBackupStorages(context.Context, string, string) ([]pve.Storage, error) {
	return []pve.Storage{{Name: "backup"}}, nil
}
func (p *deletionProbe) ListStorageContent(context.Context, string, string, string, int, string) ([]pve.StorageContent, error) {
	return []pve.StorageContent{{VMID: 10, VolID: "backup:10"}}, nil
}
func (p *deletionProbe) DeleteStorageContent(context.Context, string, string, string, string) error {
	p.backups++
	return nil
}
func (p *deletionProbe) DeleteVM(context.Context, string, string, int) error { p.deletes++; return nil }

func queuedDeletion(t *testing.T, payload string) (*Worker, vmTaskRow) {
	t.Helper()
	db := testutil.OpenIsolatedPostgreSQL(t)
	ctx := t.Context()
	at := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano)
	_, err := db.ExecContext(ctx, `INSERT INTO vms(owner_username,cluster_key,vmid,vmname,ip,password,sshkeys_json,shared_usernames_json,security_group_name,config_json,prefer_status_json,real_status_json,sync_state,created_at,updated_at,delete_requested_at,delete_execute_after) VALUES ('alice','lab',10,'vm','','','[]','[]','','{}','{"intent":"delete_pending"}','{}','deleting',$1,$1,$1,$1)`, at)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO vm_tasks(vm_id,seq,kind,payload_json,status,created_at,updated_at) SELECT id,1,'delete',$1,'pending',$2,$2 FROM vms`, payload, at)
	if err != nil {
		t.Fatal(err)
	}
	w := &Worker{db: db}
	tasks, err := w.pendingTasks(ctx)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("pending tasks %v %v", tasks, err)
	}
	return w, tasks[0]
}

func TestDeletionBarrier(t *testing.T) {
	for _, tc := range []struct {
		name, payload string
		restoreFirst  bool
	}{
		{"immediate", `{"immediate":true}`, true}, {"expired", `{"expired":true}`, false}, {"apply", `{}`, true}, {"restart", `{}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, task := queuedDeletion(t, tc.payload)
			ctx := t.Context()
			if err := w.markTaskRunning(ctx, task); err != nil {
				t.Fatal(err)
			}
			if tc.name == "apply" {
				task.Kind = "apply"
			}
			restore := func() bool {
				res, err := w.db.ExecContext(ctx, `UPDATE vms SET delete_requested_at=NULL,version=version+1 WHERE id=$1 AND delete_started_at IS NULL AND deleted_at IS NULL`, task.VM.ID)
				if err != nil {
					t.Fatal(err)
				}
				n, _ := res.RowsAffected()
				return n == 1
			}
			if tc.name == "restart" {
				if err := w.beginCleanup(ctx, task.VM, task.TaskID); err != nil {
					t.Fatal(err)
				}
				if _, _, err := w.recoverAbandonedRunningTasks(ctx); err != nil {
					t.Fatal(err)
				}
				if restore() {
					t.Fatal("restart lost deletion barrier")
				}
				tasks, err := w.pendingTasks(ctx)
				if err != nil || len(tasks) != 1 {
					t.Fatal(err)
				}
				task = tasks[0]
				if err = w.markTaskRunning(ctx, task); err != nil {
					t.Fatal(err)
				}
			}
			fake := &deletionProbe{before: func() {
				if tc.restoreFirst && !restore() {
					t.Fatal("restore should win")
				}
			}, after: func() {
				if restore() {
					t.Fatal("restore succeeded after barrier")
				}
			}}
			w.deletion = fake
			err := w.runTask(ctx, task)
			if tc.restoreFirst {
				if !errors.Is(err, errTaskChanged) || fake.snapshots+fake.backups+fake.deletes != 0 {
					t.Fatalf("cleanup after restore: %v %+v", err, fake)
				}
			} else if err != nil || fake.snapshots != 1 || fake.backups != 1 || fake.deletes != 1 {
				t.Fatalf("missing cleanup: %v %+v", err, fake)
			}
		})
	}
}
func TestSingleLeaderAndAtomicClaims(t *testing.T) {
	w, task := queuedDeletion(t, `{}`)
	other := &Worker{db: w.db}
	ctx := t.Context()
	conn, err := w.acquireLeadership(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer discardLeader(conn)
	if err = w.ensureMaintenanceTasks(ctx); err != nil {
		t.Fatal(err)
	}
	ms, err := w.pendingMaintenanceTasks(ctx)
	if err != nil || len(ms) == 0 {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, worker := range []*Worker{w, other} {
		go func() { results <- worker.markTaskRunning(ctx, task) }()
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) || !errors.Is(errors.Join(a, b), errTaskChanged) {
		t.Fatalf("claims %v %v", a, b)
	}
	if err = w.markMaintenanceTaskRunning(ctx, ms[0].TaskID); err != nil {
		t.Fatal(err)
	}
	if err = other.markMaintenanceTaskRunning(ctx, ms[0].TaskID); !errors.Is(err, errTaskChanged) {
		t.Fatal(err)
	}
	if err = other.Run(ctx); err == nil {
		t.Fatal("second worker became leader")
	}
	var attempts int
	if err = w.db.QueryRowContext(ctx, "SELECT attempt_count FROM vm_tasks WHERE id=$1 AND status='running'", task.TaskID).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatal(err, attempts)
	}
}

func TestLostLeaderCannotResumeOrCompleteAnotherClaim(t *testing.T) {
	w, task := queuedDeletion(t, `{}`)
	ctx := t.Context()
	leader, err := w.acquireLeadership(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w.leader = leader
	if err = w.markTaskRunning(ctx, task); err != nil {
		t.Fatal(err)
	}
	discardLeader(leader)
	next := &Worker{db: w.db}
	next.leader, err = next.acquireLeadership(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer discardLeader(next.leader)
	if _, _, err = next.recoverAbandonedRunningTasks(ctx); err != nil {
		t.Fatal(err)
	}
	tasks, err := next.pendingTasks(ctx)
	if err != nil || len(tasks) != 1 {
		t.Fatal(err, tasks)
	}
	if err = next.markTaskRunning(ctx, tasks[0]); err != nil {
		t.Fatal(err)
	}
	if err = w.beginCleanup(ctx, task.VM, task.TaskID); err == nil {
		t.Fatal("old leader can start deletion")
	}
	if err = w.markTaskDone(ctx, task.TaskID); err == nil {
		t.Fatal("old leader can finish new claim")
	}
}

func TestInterruptedRebootRequiresManualReconciliation(t *testing.T) {
	w, task := queuedDeletion(t, `{"power":"reboot"}`)
	ctx := t.Context()
	if _, err := w.db.ExecContext(ctx, `UPDATE vm_tasks SET status='running',kind='power',attempt_count=1 WHERE id=$1`, task.TaskID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.recoverAbandonedRunningTasks(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := w.db.QueryRowContext(ctx, `SELECT status FROM vm_tasks WHERE id=$1`, task.TaskID).Scan(&status); err != nil || status != "failed" {
		t.Fatal(status, err)
	}
	if vmTaskReady(vmTaskRow{Kind: "power", Status: "failed", AttemptCount: 1, PayloadJSON: task.PayloadJSON}, time.Now().Add(time.Hour)) {
		t.Fatal("reboot can replay automatically")
	}
}
