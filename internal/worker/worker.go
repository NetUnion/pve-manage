package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	"github.com/NetUnion/pve-manage/internal/pve"
	"github.com/NetUnion/pve-manage/internal/vmname"
	"golang.org/x/crypto/ssh"
)

type deletionClient interface {
	FindVMNode(context.Context, string, int) (string, bool, error)
	ShutdownVM(context.Context, string, string, int) error
	StopVM(context.Context, string, string, int) error
	DeleteVM(context.Context, string, string, int) error
	ListVMSnapshots(context.Context, string, string, int) ([]pve.Snapshot, error)
	DeleteVMSnapshot(context.Context, string, string, int, string) error
	ListBackupStorages(context.Context, string, string) ([]pve.Storage, error)
	ListStorageContent(context.Context, string, string, string, int, string) ([]pve.StorageContent, error)
	DeleteStorageContent(context.Context, string, string, string, string) error
}

type Worker struct {
	leader   *sql.Conn
	logger   *slog.Logger
	db       *sql.DB
	config   *config.App
	pve      *pve.Client
	deletion deletionClient
}

const (
	maintenanceTaskInterval   = 10 * time.Minute
	maintenanceTaskRetryAfter = 1 * time.Minute
	abandonedRunningTaskAfter = 30 * time.Minute
	maxVMTaskAutoRetries      = 5
	maxPendingVMTasks         = 20
)

type vmRow struct {
	ID                  int64
	OwnerUsername       string
	ClusterKey          string
	VMID                int
	VMName              string
	IP                  string
	Node                string
	TargetNode          sql.NullString
	Password            string
	SSHKeysJSON         string
	SharedUsernamesJSON string
	SecurityGroupName   string
	UESTCRestricted     bool
	ConfigJSON          string
	PreferStatusJSON    string
	RealStatusJSON      string
	SyncState           string
	Managed             bool
	TaskQueuePaused     bool
	Version             int
	DeleteRequestedAt   sql.NullString
	DeleteExecuteAfter  sql.NullString
}

type vmMetricPoint struct {
	Time      string  `json:"time"`
	CPU       float64 `json:"cpu"`
	Memory    float64 `json:"memory"`
	DiskRead  float64 `json:"disk_read"`
	DiskWrite float64 `json:"disk_write"`
	DiskIO    float64 `json:"disk_io"`
	Network   float64 `json:"network"`
}

type vmTaskRow struct {
	TaskID       int64
	VM           vmRow
	Kind         string
	PayloadJSON  string
	Status       string
	Seq          int
	AttemptCount int
	UpdatedAt    string
	StartedAt    sql.NullString
	FinishedAt   sql.NullString
}

type maintenanceTaskRow struct {
	TaskID      int64
	Kind        string
	PayloadJSON string
	Status      string
	StartedAt   sql.NullString
	FinishedAt  sql.NullString
}

type securityRule struct {
	Direction string `json:"direction"`
	Action    string `json:"action"`
	Ethertype string `json:"ethertype"`
	Protocol  string `json:"protocol"`
	CIDR      string `json:"cidr"`
	PortStart *int   `json:"port_start"`
	PortEnd   *int   `json:"port_end"`
}

type securityGroupConfig struct {
	PolicyIn  string
	PolicyOut string
	Rules     []securityRule
}

type templateRecord struct {
	ClusterKey   string
	TemplateVMID int
	Name         string
	Description  *string
	OSType       *string
	RealStatus   string
}

func New(logger *slog.Logger, db *sql.DB, cfg *config.App, pveClient *pve.Client) *Worker {
	return &Worker{
		logger:   logger,
		db:       db,
		config:   cfg,
		pve:      pveClient,
		deletion: pveClient,
	}
}

func (w *Worker) Run(ctx context.Context) error {
	conn, err := w.acquireLeadership(ctx)
	if err != nil {
		return err
	}
	defer discardLeader(conn)
	// Keep all queue ownership transitions on the session holding the lock.
	// A disconnected worker cannot finalize a task claimed by its replacement.
	active := *w
	active.leader = conn
	w = &active
	ctx, stopLeader := context.WithCancel(ctx)
	done := make(chan struct{})
	go monitorLeader(ctx, conn, stopLeader, done)
	defer func() { stopLeader(); <-done }()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	w.logger.Info("worker started")
	recoverCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	recoveredMaintenance, recoveredVM, err := w.recoverAbandonedRunningTasks(recoverCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("recover abandoned running tasks: %w", err)
	} else {
		w.logger.InfoContext(ctx, "abandoned running tasks recovered", "maintenance_tasks", recoveredMaintenance, "vm_tasks", recoveredVM)
	}

	for {
		if err := w.syncOnce(ctx); err != nil {
			w.logger.Error("worker sync failed", "error", err)
		}

		select {
		case <-ctx.Done():
			w.logger.Info("worker stopped")
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// An interrupted reboot may already have reached PVE. Leave it for manual
// verification rather than issuing an automatic second reboot.
const recoverVMTasksSQL = `
 UPDATE vm_tasks
 SET status=CASE WHEN kind='reboot' OR (kind='power' AND payload_json::jsonb->>'power'='reboot') THEN 'failed' ELSE 'pending' END,
     error=CASE WHEN kind='reboot' OR (kind='power' AND payload_json::jsonb->>'power'='reboot') THEN 'Worker interrupted; verify reboot outcome before manual retry' END,
     started_at=NULL,finished_at=NULL,updated_at=$1
 WHERE status='running'`

func (w *Worker) recoverAbandonedRunningTasks(ctx context.Context) (int64, int64, error) {
	now := timestamp()
	res, err := w.control().ExecContext(ctx, `
		UPDATE maintenance_tasks
		SET status = 'pending',
		    error = NULL,
		    started_at = NULL,
		    finished_at = NULL,
		    updated_at = $1
		WHERE status = 'running'
	`, now)
	if err != nil {
		return 0, 0, err
	}
	maintenanceCount, _ := res.RowsAffected()
	res, err = w.control().ExecContext(ctx, recoverVMTasksSQL, now)
	if err != nil {
		return maintenanceCount, 0, err
	}
	vmCount, _ := res.RowsAffected()
	return maintenanceCount, vmCount, nil
}

func (w *Worker) recoverStaleRunningTasks(ctx context.Context) (int64, int64, error) {
	now := timestamp()
	cutoff := time.Now().UTC().Add(-abandonedRunningTaskAfter).Format(time.RFC3339Nano)
	res, err := w.control().ExecContext(ctx, `
		UPDATE maintenance_tasks
		SET status = 'pending',
		    error = NULL,
		    started_at = NULL,
		    finished_at = NULL,
		    updated_at = $1
		WHERE status = 'running'
		  AND updated_at <= $2
	`, now, cutoff)
	if err != nil {
		return 0, 0, err
	}
	maintenanceCount, _ := res.RowsAffected()
	res, err = w.control().ExecContext(ctx, recoverVMTasksSQL+` AND updated_at <= $2`, now, cutoff)
	if err != nil {
		return maintenanceCount, 0, err
	}
	vmCount, _ := res.RowsAffected()
	return maintenanceCount, vmCount, nil
}

func (w *Worker) syncOnce(ctx context.Context) error {
	recoveredMaintenance, recoveredVM, err := w.recoverStaleRunningTasks(ctx)
	if err != nil {
		w.logger.WarnContext(ctx, "recover stale running tasks failed", "error", err)
	} else if recoveredMaintenance > 0 || recoveredVM > 0 {
		w.logger.WarnContext(ctx, "stale running tasks recovered", "maintenance_tasks", recoveredMaintenance, "vm_tasks", recoveredVM)
	}
	if err := w.ensureMaintenanceTasks(ctx); err != nil {
		return err
	}

	maintenanceTasks, err := w.pendingMaintenanceTasks(ctx)
	if err != nil {
		return err
	}
	for _, task := range maintenanceTasks {
		if err := w.markMaintenanceTaskRunning(ctx, task.TaskID); err != nil {
			w.logger.ErrorContext(ctx, "update running maintenance task state", "task_id", task.TaskID, "error", err)
			continue
		}
		if err := w.runMaintenanceTask(ctx, task); err != nil {
			w.logger.ErrorContext(ctx, "run maintenance task failed", "task_id", task.TaskID, "kind", task.Kind, "error", err)
			if updateErr := w.markMaintenanceTaskFailed(ctx, task.TaskID, err.Error()); updateErr != nil {
				w.logger.ErrorContext(ctx, "update failed maintenance task state", "task_id", task.TaskID, "error", updateErr)
			}
			continue
		}
		if err := w.markMaintenanceTaskDone(ctx, task.TaskID); err != nil {
			w.logger.ErrorContext(ctx, "update done maintenance task state", "task_id", task.TaskID, "error", err)
		}
	}

	if err := w.ensureExpiredDeleteTasks(ctx); err != nil {
		return err
	}
	if err := w.cancelSupersededTasksForDeletingVMs(ctx); err != nil {
		return err
	}

	tasks, err := w.pendingTasks(ctx)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if err := w.markTaskRunning(ctx, task); err != nil {
			w.logger.ErrorContext(ctx, "update running task state", "task_id", task.TaskID, "error", err)
			continue
		}
		task.AttemptCount++
		if err := w.runTask(ctx, task); err != nil {
			if errors.Is(err, errTaskChanged) {
				// A restore or newer revision has superseded this execution.
				if _, cancelErr := w.control().ExecContext(ctx, `UPDATE vm_tasks SET status='canceled',finished_at=$1,updated_at=$1 WHERE id=$2 AND status='running' AND attempt_count=$3`, timestamp(), task.TaskID, task.AttemptCount); cancelErr != nil {
					return cancelErr
				}
				continue
			}
			w.logger.ErrorContext(ctx, "run vm task failed", "task_id", task.TaskID, "vm_id", task.VM.ID, "kind", task.Kind, "error", err)
			if updateErr := w.markTaskFailed(ctx, task.TaskID, err.Error()); updateErr != nil {
				w.logger.ErrorContext(ctx, "update failed task state", "task_id", task.TaskID, "error", updateErr)
			}
			if task.AttemptCount > maxVMTaskAutoRetries || isReboot(task) {
				if updateErr := w.markFailed(ctx, task.VM, err.Error()); updateErr != nil {
					w.logger.ErrorContext(ctx, "update failed vm state", "vm_id", task.VM.ID, "error", updateErr)
				}
			}
			continue
		}
	}
	if err := w.purgeOldTasks(ctx); err != nil {
		w.logger.WarnContext(ctx, "purge vm task history failed", "error", err)
	}
	if err := w.purgeOldMaintenanceTasks(ctx); err != nil {
		w.logger.WarnContext(ctx, "purge maintenance task history failed", "error", err)
	}
	return nil
}

func (w *Worker) ensureMaintenanceTasks(ctx context.Context) error {
	const kind = "inventory_scan"
	var latestStatus string
	var finishedAt sql.NullString
	err := w.db.QueryRowContext(ctx, `
		SELECT status, finished_at
		FROM maintenance_tasks
		WHERE kind = $1
		ORDER BY id DESC
		LIMIT 1
	`, kind).Scan(&latestStatus, &finishedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		if latestStatus == "pending" || latestStatus == "running" {
			return nil
		}
		if finishedAt.Valid {
			if t, parseErr := parseTime(finishedAt.String); parseErr == nil && time.Since(t) < maintenanceTaskInterval {
				return nil
			}
		}
	}
	now := timestamp()
	_, err = w.db.ExecContext(ctx, `
		INSERT INTO maintenance_tasks(kind, payload_json, status, created_at, updated_at)
		VALUES($1, $2, 'pending', $3, $4)
	`, kind, "{}", now, now)
	return err
}

func (w *Worker) pendingMaintenanceTasks(ctx context.Context) ([]maintenanceTaskRow, error) {
	rows, err := w.db.QueryContext(ctx, `
		SELECT id, kind, payload_json, status, started_at, finished_at
		FROM maintenance_tasks
		WHERE status = 'pending'
		   OR (status = 'failed' AND updated_at <= $1)
		ORDER BY id
		LIMIT 10
	`, time.Now().UTC().Add(-maintenanceTaskRetryAfter).Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]maintenanceTaskRow, 0)
	for rows.Next() {
		var item maintenanceTaskRow
		var payload string
		if err := rows.Scan(&item.TaskID, &item.Kind, &payload, &item.Status, &item.StartedAt, &item.FinishedAt); err != nil {
			return nil, err
		}
		item.PayloadJSON = payload
		items = append(items, item)
	}
	return items, rows.Err()
}

func (w *Worker) runMaintenanceTask(ctx context.Context, task maintenanceTaskRow) error {
	switch task.Kind {
	case "inventory_scan":
		if _, err := w.control().ExecContext(ctx, `DELETE FROM vm_request_keys WHERE created_at < now()-interval '24 hours'`); err != nil {
			return err
		}
		return w.scanPVE(ctx)
	default:
		return fmt.Errorf("unknown maintenance task kind %q", task.Kind)
	}
}

func (w *Worker) markMaintenanceTaskRunning(ctx context.Context, taskID int64) error {
	now := timestamp()
	return requireUpdate(w.control().ExecContext(ctx, `
		UPDATE maintenance_tasks
		SET status = 'running',
		    error = NULL,
		    started_at = COALESCE(started_at, $1),
		    finished_at = NULL,
		    updated_at = $2
		WHERE id = $3 AND status IN ('pending','failed')
	`, now, now, taskID))
}

func (w *Worker) markMaintenanceTaskDone(ctx context.Context, taskID int64) error {
	now := timestamp()
	_, err := w.control().ExecContext(ctx, `
		UPDATE maintenance_tasks
		SET status = 'done', error = NULL, finished_at = COALESCE(finished_at, $1), updated_at = $2
		WHERE id = $3 AND status='running'
	`, now, now, taskID)
	return err
}

func (w *Worker) markMaintenanceTaskFailed(ctx context.Context, taskID int64, message string) error {
	now := timestamp()
	_, err := w.control().ExecContext(ctx, `
		UPDATE maintenance_tasks
		SET status = 'failed', error = $1, updated_at = $2, finished_at = COALESCE(finished_at, $3)
		WHERE id = $4 AND status='running'
	`, message, now, now, taskID)
	return err
}

func (w *Worker) purgeOldMaintenanceTasks(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339Nano)
	_, err := w.db.ExecContext(ctx, `
		DELETE FROM maintenance_tasks
		WHERE status IN ('done', 'failed', 'canceled')
		  AND finished_at IS NOT NULL
		  AND finished_at < $1
	`, cutoff)
	return err
}

func (w *Worker) purgeOldTasks(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339Nano)
	if _, err := w.db.ExecContext(ctx, `
		DELETE FROM vm_tasks
		WHERE status IN ('done', 'failed', 'canceled')
		  AND finished_at IS NOT NULL
		  AND finished_at < $1
	`, cutoff); err != nil {
		return err
	}
	_, err := w.db.ExecContext(ctx, `
		DELETE FROM vm_tasks
		WHERE vm_id IN (
			SELECT id
			FROM vms
			WHERE deleted_at IS NOT NULL
			  AND deleted_at < $1
		)
	`, cutoff)
	return err
}

func (w *Worker) pendingTasks(ctx context.Context) ([]vmTaskRow, error) {
	rows, err := w.db.QueryContext(ctx, `
		SELECT
			vt.id, vt.kind, vt.payload_json, vt.status, vt.seq, vt.attempt_count, vt.updated_at, vt.started_at, vt.finished_at,
			v.id, v.owner_username, v.cluster_key, v.vmid, v.vmname, v.ip, COALESCE(v.node, ''), v.target_node, v.password, v.sshkeys_json, v.shared_usernames_json,
			v.security_group_name, v.uestc_restricted, v.config_json, v.prefer_status_json, v.real_status_json,
			v.sync_state, v.managed, v.task_queue_paused, v.version, v.delete_requested_at, v.delete_execute_after
		FROM vm_tasks vt
		JOIN vms v ON v.id = vt.vm_id
		WHERE v.deleted_at IS NULL
		  AND v.managed = 1
		  AND v.task_queue_paused = 0
		  AND (
		    vt.status = 'pending'
		    OR (
		      vt.status = 'failed'
		      AND vt.attempt_count BETWEEN 1 AND $1
		    )
		  )
		  AND NOT EXISTS (
		      SELECT 1
		      FROM vm_tasks prev
		      WHERE prev.vm_id = vt.vm_id
		        AND prev.seq < vt.seq
		        AND prev.status NOT IN ('done', 'canceled')
		  )
		ORDER BY vt.vm_id, vt.seq, vt.id
	`, maxVMTaskAutoRetries)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]vmTaskRow, 0)
	now := time.Now().UTC()
	for rows.Next() {
		var current vmTaskRow
		if err := rows.Scan(
			&current.TaskID,
			&current.Kind,
			&current.PayloadJSON,
			&current.Status,
			&current.Seq,
			&current.AttemptCount,
			&current.UpdatedAt,
			&current.StartedAt,
			&current.FinishedAt,
			&current.VM.ID,
			&current.VM.OwnerUsername,
			&current.VM.ClusterKey,
			&current.VM.VMID,
			&current.VM.VMName,
			&current.VM.IP,
			&current.VM.Node,
			&current.VM.TargetNode,
			&current.VM.Password,
			&current.VM.SSHKeysJSON,
			&current.VM.SharedUsernamesJSON,
			&current.VM.SecurityGroupName,
			&current.VM.UESTCRestricted,
			&current.VM.ConfigJSON,
			&current.VM.PreferStatusJSON,
			&current.VM.RealStatusJSON,
			&current.VM.SyncState,
			&current.VM.Managed,
			&current.VM.TaskQueuePaused,
			&current.VM.Version,
			&current.VM.DeleteRequestedAt,
			&current.VM.DeleteExecuteAfter,
		); err != nil {
			return nil, err
		}
		if !vmTaskReady(current, now) {
			continue
		}
		items = append(items, current)
		if len(items) == maxPendingVMTasks {
			break
		}
	}
	return items, rows.Err()
}

func isReboot(task vmTaskRow) bool {
	return task.Kind == "reboot" || (task.Kind == "power" && stringFromMap(parseJSONMap(task.PayloadJSON), "power", "") == "reboot")
}

func vmTaskReady(task vmTaskRow, now time.Time) bool {
	if task.Status == "pending" {
		return true
	}
	if isReboot(task) {
		return false
	}
	delay, ok := vmTaskRetryDelay(task.AttemptCount)
	if !ok {
		return false
	}
	updatedAt, err := parseTime(task.UpdatedAt)
	if err != nil {
		return true
	}
	return !now.Before(updatedAt.Add(delay))
}

func vmTaskRetryDelay(attemptCount int) (time.Duration, bool) {
	if attemptCount < 1 || attemptCount > maxVMTaskAutoRetries {
		return 0, false
	}
	return time.Minute * time.Duration(1<<(attemptCount-1)), true
}

func (w *Worker) ensureExpiredDeleteTasks(ctx context.Context) error {
	now := timestamp()
	rows, err := w.db.QueryContext(ctx, `
		SELECT id
		FROM vms v
		WHERE v.deleted_at IS NULL
		  AND v.managed = 1
		  AND v.task_queue_paused = 0
		  AND v.delete_requested_at IS NOT NULL
		  AND v.delete_execute_after IS NOT NULL
		  AND v.delete_execute_after <= $1
		  AND NOT EXISTS (
		      SELECT 1
		      FROM vm_tasks vt
		      WHERE vt.vm_id = v.id
		        AND vt.kind = 'delete'
		        AND vt.status IN ('pending', 'running', 'failed')
		  )
	`, now)
	if err != nil {
		return err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := w.queueVMTask(ctx, id, "delete", map[string]any{"vm_id": id, "expired": true}); err != nil {
			return err
		}
		w.logger.InfoContext(ctx, "queued expired vm delete", "vm_id", id)
	}
	return nil
}

func (w *Worker) cancelSupersededTasksForDeletingVMs(ctx context.Context) error {
	now := timestamp()
	_, err := w.control().ExecContext(ctx, `
		UPDATE vm_tasks
		SET status = 'canceled', updated_at = $1, finished_at = COALESCE(finished_at, $2)
		WHERE kind <> 'delete'
		  AND status NOT IN ('done', 'canceled')
		  AND vm_id IN (
		      SELECT id
		      FROM vms
		      WHERE deleted_at IS NULL
		        AND delete_requested_at IS NOT NULL
		  )
	`, now, now)
	return err
}

func (w *Worker) queueVMTask(ctx context.Context, vmID int64, kind string, payload any) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// An expiration scan may race a restore or a new deletion.
	var due bool
	err = tx.QueryRowContext(ctx, `SELECT delete_requested_at IS NOT NULL AND delete_execute_after IS NOT NULL AND delete_execute_after <= $2
 FROM vms WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, vmID, timestamp()).Scan(&due)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || !due {
		return err
	}
	var queued bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM vm_tasks WHERE vm_id=$1 AND kind='delete' AND status IN ('pending','running','failed'))`, vmID).Scan(&queued); err != nil || queued {
		return err
	}

	var nextSeq int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(seq), 0) + 1
		FROM vm_tasks
		WHERE vm_id = $1
	`, vmID).Scan(&nextSeq); err != nil {
		return err
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now := timestamp()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO vm_tasks(vm_id, seq, kind, payload_json, status, created_at, updated_at)
		VALUES($1,$2,$3,$4, 'pending', $5, $6)
	`, vmID, nextSeq, kind, string(payloadJSON), now, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (w *Worker) runTask(ctx context.Context, task vmTaskRow) error {
	var err error
	switch task.Kind {
	case "provision", "apply":
		err = w.syncVM(ctx, task.VM, task.TaskID)
	case "power":
		var payload map[string]any
		if e := json.Unmarshal([]byte(task.PayloadJSON), &payload); e != nil {
			return fmt.Errorf("invalid power task payload: %w", e)
		}
		err = w.runPowerTask(ctx, task.VM, stringFromMap(payload, "power", ""))
	case "reboot":
		err = w.runRebootTask(ctx, task.VM)
	case "delete":
		var payload map[string]any
		if e := json.Unmarshal([]byte(task.PayloadJSON), &payload); e != nil {
			return fmt.Errorf("invalid delete task payload: %w", e)
		}
		var prefer map[string]any
		if e := json.Unmarshal([]byte(task.VM.PreferStatusJSON), &prefer); e != nil {
			return fmt.Errorf("invalid prefer_status_json: %w", e)
		}
		err = w.syncDelete(ctx, task.VM, task.TaskID, prefer, payload)
	default:
		return fmt.Errorf("unknown task kind %q", task.Kind)
	}
	if err != nil {
		return err
	}
	return w.markTaskDone(ctx, task.TaskID)
}

func (w *Worker) runPowerTask(ctx context.Context, vm vmRow, power string) error {
	node := vm.Node
	var err error
	if node == "" {
		node, _, err = w.pve.FindVMNode(ctx, vm.ClusterKey, vm.VMID)
		if err != nil {
			return err
		}
	}
	if node == "" {
		return nil
	}
	if err := w.applyPower(ctx, vm, node, power); err != nil {
		return err
	}
	status, err := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID)
	if err != nil {
		return err
	}
	return w.markSynced(ctx, vm, map[string]any{
		"intent":         "present",
		"power":          stringFromMap(status, "status", power),
		"vmid":           vm.VMID,
		"node":           node,
		"last_synced_at": timestamp(),
	})
}

func (w *Worker) runRebootTask(ctx context.Context, vm vmRow) error {
	node := vm.Node
	var err error
	if node == "" {
		node, _, err = w.pve.FindVMNode(ctx, vm.ClusterKey, vm.VMID)
		if err != nil {
			return err
		}
	}
	if node == "" {
		return nil
	}
	return w.applyPower(ctx, vm, node, "reboot")
}

func (w *Worker) markTaskRunning(ctx context.Context, task vmTaskRow) error {
	now := timestamp()
	return requireUpdate(w.control().ExecContext(ctx, `
		UPDATE vm_tasks
		SET status = 'running',
		    error = NULL,
		    attempt_count = attempt_count + 1,
		    started_at = COALESCE(started_at, $1),
		    finished_at = NULL,
		    updated_at = $2
		WHERE id = $3 AND status = $4 AND status IN ('pending','failed') AND attempt_count = $5
 AND EXISTS (SELECT 1 FROM vms v WHERE v.id=vm_tasks.vm_id AND v.version=$6 AND v.deleted_at IS NULL AND v.managed=1 AND v.task_queue_paused=0)
	`, now, now, task.TaskID, task.Status, task.AttemptCount, task.VM.Version))
}

func (w *Worker) markTaskDone(ctx context.Context, taskID int64) error {
	now := timestamp()
	_, err := w.control().ExecContext(ctx, `
		UPDATE vm_tasks
		SET status = 'done', error = NULL, finished_at = COALESCE(finished_at, $1), updated_at = $2
		WHERE id = $3 AND status='running'
	`, now, now, taskID)
	return err
}

func (w *Worker) markTaskFailed(ctx context.Context, taskID int64, message string) error {
	now := timestamp()
	_, err := w.control().ExecContext(ctx, `
		UPDATE vm_tasks
		SET status = 'failed', error = $1, updated_at = $2, finished_at = COALESCE(finished_at, $3)
		WHERE id = $4 AND status='running'
	`, message, now, now, taskID)
	return err
}

func (w *Worker) scanPVE(ctx context.Context) error {
	var errs []error
	if err := w.syncTemplates(ctx); err != nil {
		errs = append(errs, fmt.Errorf("templates: %w", err))
	}
	if err := w.syncNodeMetrics(ctx); err != nil {
		errs = append(errs, fmt.Errorf("node metrics: %w", err))
	}
	if err := w.syncUnmanagedVMs(ctx); err != nil {
		errs = append(errs, fmt.Errorf("existing vms: %w", err))
	}
	if err := w.syncVMMetrics(ctx); err != nil {
		errs = append(errs, fmt.Errorf("vm metrics: %w", err))
	}
	return errors.Join(errs...)
}

func (w *Worker) syncTemplates(ctx context.Context) error {
	now := timestamp()
	for clusterKey := range w.config.Root.Cluster {
		templates, err := w.pve.ListTemplates(ctx, clusterKey)
		if err != nil {
			return fmt.Errorf("cluster %s: %w", clusterKey, err)
		}
		for _, tpl := range templates {
			real, _ := json.Marshal(map[string]any{
				"node":          tpl.Node,
				"template_vmid": tpl.VMID,
				"config":        tpl.Config,
				"last_seen_at":  now,
			})
			name := tpl.Name
			if name == "" {
				name = fmt.Sprintf("template-%d", tpl.VMID)
			}
			var osType *string
			if tpl.OSType != "" {
				osType = &tpl.OSType
			}
			record := templateRecord{
				ClusterKey:   clusterKey,
				TemplateVMID: tpl.VMID,
				Name:         name,
				OSType:       osType,
				RealStatus:   string(real),
			}
			if err := w.upsertTemplate(ctx, record, now); err != nil {
				return err
			}
		}
		w.logger.InfoContext(ctx, "templates scanned", "cluster", clusterKey, "count", len(templates))
	}
	return nil
}

func (w *Worker) syncUnmanagedVMs(ctx context.Context) error {
	now := timestamp()
	for clusterKey := range w.config.Root.Cluster {
		resources, err := w.pve.ListVMResources(ctx, clusterKey)
		if err != nil {
			return fmt.Errorf("cluster %s: %w", clusterKey, err)
		}
		count := 0
		seenVMIDs := make([]int, 0, len(resources))
		for _, resource := range resources {
			if resource.Type != "qemu" || resource.VMID <= 0 {
				continue
			}
			seenVMIDs = append(seenVMIDs, resource.VMID)
			if err := w.upsertUnmanagedVM(ctx, clusterKey, resource, now); err != nil {
				return err
			}
			count++
		}
		removed, err := w.markMissingUnmanagedVMsDeleted(ctx, clusterKey, seenVMIDs, now)
		if err != nil {
			return err
		}
		w.logger.InfoContext(ctx, "existing pve vms scanned", "cluster", clusterKey, "count", count)
		if removed > 0 {
			w.logger.InfoContext(ctx, "missing unmanaged pve vms marked deleted", "cluster", clusterKey, "count", removed)
		}
	}
	return nil
}

func (w *Worker) syncVM(ctx context.Context, vm vmRow, taskID int64) error {
	var prefer map[string]any
	if err := json.Unmarshal([]byte(vm.PreferStatusJSON), &prefer); err != nil {
		return fmt.Errorf("invalid prefer_status_json: %w", err)
	}

	intent, _ := prefer["intent"].(string)
	if intent == "delete_pending" || vm.SyncState == "deleting" || vm.DeleteRequestedAt.Valid {
		return w.syncDelete(ctx, vm, taskID, prefer, nil)
	}
	return w.syncPresent(ctx, vm, prefer)
}

func (w *Worker) syncPresent(ctx context.Context, vm vmRow, prefer map[string]any) (err error) {
	cluster, ok := w.config.Root.Cluster[vm.ClusterKey]
	if !ok {
		return fmt.Errorf("unknown cluster %s", vm.ClusterKey)
	}
	node, exists, err := w.pve.FindVMNode(ctx, vm.ClusterKey, vm.VMID)
	if err != nil {
		return err
	}
	created := false
	if !exists {
		node, err = w.createVM(ctx, vm, prefer, cluster)
		if err != nil {
			return err
		}
		created = true
	}
	if created {
		defer func() {
			if err != nil {
				w.logger.WarnContext(ctx, "rollback failed provision", "cluster", vm.ClusterKey, "vmid", vm.VMID, "error", err)
				if cleanupErr := w.rollbackProvision(ctx, vm, node); cleanupErr != nil {
					w.logger.WarnContext(ctx, "rollback provision failed", "cluster", vm.ClusterKey, "vmid", vm.VMID, "error", cleanupErr)
				}
			}
		}()
	}
	if node != "" && vm.Node != node {
		if err := w.markNode(ctx, vm, node); err != nil {
			return err
		}
	}
	if err := w.ensureOwnerPoolMembership(ctx, vm); err != nil {
		return err
	}
	if err := w.configureVM(ctx, vm, prefer, cluster, node); err != nil {
		return err
	}
	// Older records can contain a completed reboot command in desired state.
	desiredPower := stringFrom(prefer, "power", "running")
	if desiredPower == "reboot" {
		desiredPower = "running"
	}
	if err = w.applyPower(ctx, vm, node, desiredPower); err != nil {
		return err
	}
	status, _ := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID)
	power, _ := status["status"].(string)
	if power == "" {
		power = desiredPower
	}
	err = w.markSynced(ctx, vm, map[string]any{
		"intent":         "present",
		"power":          power,
		"vmid":           vm.VMID,
		"node":           node,
		"ip":             vm.IP,
		"last_synced_at": timestamp(),
	})
	return err
}

func (w *Worker) ensureOwnerPoolMembership(ctx context.Context, vm vmRow) error {
	poolID := userPoolID(vm.OwnerUsername)
	if err := w.pve.EnsurePool(ctx, vm.ClusterKey, poolID); err != nil {
		return err
	}
	return w.pve.SetPoolVMs(ctx, vm.ClusterKey, poolID, vm.VMID)
}

func (w *Worker) rollbackProvision(ctx context.Context, vm vmRow, node string) error {
	if node == "" {
		return nil
	}
	if err := w.pve.DeleteVM(ctx, vm.ClusterKey, node, vm.VMID); err != nil {
		return err
	}
	return nil
}

func (w *Worker) createVM(ctx context.Context, vm vmRow, prefer map[string]any, cluster config.Cluster) (string, error) {
	templateVMID := intFrom(prefer, "template_vmid")
	if templateVMID <= 0 {
		return "", fmt.Errorf("template_vmid is required")
	}
	templates, err := w.pve.ListTemplates(ctx, vm.ClusterKey)
	if err != nil {
		return "", err
	}
	var template pve.Template
	found := false
	for _, tpl := range templates {
		if tpl.VMID == templateVMID {
			template = tpl
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("template %d not found in template-pool", templateVMID)
	}
	targetNode := ""
	if vm.TargetNode.Valid {
		targetNode = strings.TrimSpace(vm.TargetNode.String)
	}
	if targetNode == "" {
		targetNode = strings.TrimSpace(stringFrom(prefer, "target_node", ""))
	}
	if targetNode == "" {
		targetNode = strings.TrimSpace(vm.Node)
	}
	if targetNode == "" {
		targetNode = template.Node
	}
	storage := stringFrom(prefer, "storage_key", "")
	if storage == "" {
		return "", fmt.Errorf("storage_key is required")
	}
	cloneStorage := storage
	if option, ok := cluster.StorageByKey(storage); ok && !option.AvailableOn(template.Node) {
		cloneStorage = option.CloneStorage
		if cloneStorage == "" {
			return "", fmt.Errorf("storage %s is unavailable on template node %s and has no clone_storage", storage, template.Node)
		}
	}
	desiredName := vmname.Prefixed(vm.OwnerUsername, vm.VMName)
	if err := vmname.ValidatePVE(desiredName); err != nil {
		return "", err
	}
	poolID := userPoolID(vm.OwnerUsername)
	if err := w.pve.EnsurePool(ctx, vm.ClusterKey, poolID); err != nil {
		return "", err
	}
	if err := w.pve.CloneFull(ctx, vm.ClusterKey, template.Node, template.VMID, vm.VMID, desiredName, cloneStorage, poolID); err != nil {
		return "", err
	}
	currentNode := template.Node
	if targetNode != "" && targetNode != template.Node {
		if err := w.pve.MigrateVM(ctx, vm.ClusterKey, template.Node, vm.VMID, targetNode, cloneStorage); err != nil {
			if cleanupErr := w.pve.DeleteVM(ctx, vm.ClusterKey, currentNode, vm.VMID); cleanupErr != nil {
				w.logger.WarnContext(ctx, "cleanup failed vm after migration error", "cluster", vm.ClusterKey, "vmid", vm.VMID, "node", currentNode, "error", cleanupErr)
			}
			return "", err
		}
		currentNode = targetNode
	}
	if node, ok, err := w.pve.FindVMNode(ctx, vm.ClusterKey, vm.VMID); err != nil {
		return "", err
	} else if ok {
		return node, nil
	}
	return currentNode, nil
}

func (w *Worker) configureVM(ctx context.Context, vm vmRow, prefer map[string]any, cluster config.Cluster, node string) error {
	bridgeKey := stringFrom(prefer, "bridge_key", "custom")
	bridge, ok := cluster.BridgeByKey(bridgeKey)
	if !ok {
		return fmt.Errorf("unknown bridge %s", bridgeKey)
	}
	cfg, err := w.pve.GetVMConfig(ctx, vm.ClusterKey, node, vm.VMID)
	if err != nil {
		return err
	}
	if err := w.applyVMConfigIfNeeded(ctx, vm, prefer, bridgeKey, bridge, cfg, node); err != nil {
		return err
	}
	if err := w.moveDiskIfNeeded(ctx, vm, prefer, cfg, node); err != nil {
		return err
	}
	if err := w.moveTPMIfNeeded(ctx, vm, cluster, cfg, node); err != nil {
		return err
	}
	if err := w.resizeDisk(ctx, vm, prefer, cfg, node); err != nil {
		return err
	}
	return w.syncFirewall(ctx, vm, prefer, bridge, node)
}

func (w *Worker) applyVMConfigIfNeeded(ctx context.Context, vm vmRow, prefer map[string]any, bridgeKey string, bridge config.BridgeConfig, cfg map[string]any, node string) error {
	params := url.Values{}
	var passwordChanged bool
	configState := parseJSONMap(vm.ConfigJSON)
	desiredName := vmname.Prefixed(vm.OwnerUsername, vm.VMName)
	if err := vmname.ValidatePVE(desiredName); err != nil {
		return err
	}
	if stringFromMap(cfg, "name", "") != desiredName {
		params.Set("name", desiredName)
	}
	if intFromMapAny(cfg, "cores") != intFrom(prefer, "cpu_cores") {
		params.Set("cores", strconv.Itoa(intFrom(prefer, "cpu_cores")))
	}
	if intFromMapAny(cfg, "memory") != intFrom(prefer, "memory_gb")*1024 {
		params.Set("memory", strconv.Itoa(intFrom(prefer, "memory_gb")*1024))
	}
	if desiredMemoryMiB := intFrom(prefer, "memory_gb") * 1024; desiredMemoryMiB > 0 {
		desiredBalloonMiB := desiredMinMemoryMiB(desiredMemoryMiB)
		if intFromMapAny(cfg, "balloon") != desiredBalloonMiB {
			params.Set("balloon", strconv.Itoa(desiredBalloonMiB))
		}
	}
	if stringFromMap(cfg, "ciuser", "") != "root" {
		params.Set("ciuser", "root")
	}
	if !boolFrom(configState, "password_synced") {
		params.Set("cipassword", vm.Password)
		passwordChanged = true
	}
	if stringFromMap(cfg, "ipconfig0", "") != fmt.Sprintf("ip=%s,gw=%s,ip6=auto", vm.IP, bridge.IPv4.Gateway) {
		params.Set("ipconfig0", fmt.Sprintf("ip=%s,gw=%s,ip6=auto", vm.IP, bridge.IPv4.Gateway))
	}
	if desiredBoot := normalizeBootOrder(stringFrom(prefer, "boot_order", "")); desiredBoot != "" {
		if stringFromMap(cfg, "boot", "") != desiredBoot {
			params.Set("boot", desiredBoot)
		}
	}
	if truthy(cfg["agent"]) {
		params.Set("agent", "0")
	}
	sshKeys, err := normalizeSSHKeyList(parseJSONStrings(vm.SSHKeysJSON))
	if err != nil {
		return fmt.Errorf("invalid ssh key list: %w", err)
	}
	desiredSSH := strings.Join(sshKeys, "\n")
	currentSSH, err := canonicalSSHKeysConfigValue(stringFromMap(cfg, "sshkeys", ""))
	if err != nil {
		return fmt.Errorf("invalid pve ssh key config: %w", err)
	}
	if currentSSH != desiredSSH {
		if desiredSSH == "" {
			params.Set("delete", "sshkeys")
		} else {
			params.Set("sshkeys", encodePVESSHKeys(desiredSSH))
		}
	}
	if currentNet0, _ := cfg["net0"].(string); currentNet0 != "" {
		desiredNet0 := rewriteNet0(currentNet0, bridgeKey)
		if desiredNet0 != "" && currentNet0 != desiredNet0 {
			params.Set("net0", desiredNet0)
		}
	} else {
		params.Set("net0", fmt.Sprintf("virtio,bridge=%s,firewall=1", bridgeKey))
	}
	if len(params) == 0 {
		return nil
	}
	if err := w.pve.SetVMConfig(ctx, vm.ClusterKey, node, vm.VMID, params); err != nil {
		return err
	}
	if passwordChanged {
		return w.markPasswordSynced(ctx, vm)
	}
	return nil
}

func desiredMinMemoryMiB(memoryMiB int) int {
	if memoryMiB <= 0 {
		return 0
	}
	return int(math.Ceil(float64(memoryMiB) * 0.75))
}

func (w *Worker) moveDiskIfNeeded(ctx context.Context, vm vmRow, prefer map[string]any, cfg map[string]any, node string) error {
	desiredStorage := strings.TrimSpace(stringFrom(prefer, "storage_key", ""))
	if desiredStorage == "" {
		desiredStorage = strings.TrimSpace(stringFromMap(parseJSONMap(vm.ConfigJSON), "storage_key", ""))
	}
	if desiredStorage == "" {
		return nil
	}
	diskKey, diskRaw := primaryDiskConfig(cfg)
	if diskKey == "" || diskRaw == "" {
		return fmt.Errorf("cannot determine primary disk")
	}
	currentStorage := storageKeyFromDisk(diskRaw)
	if currentStorage == "" || currentStorage == desiredStorage {
		return nil
	}
	return w.pve.MoveDisk(ctx, vm.ClusterKey, node, vm.VMID, diskKey, desiredStorage)
}

func (w *Worker) moveTPMIfNeeded(ctx context.Context, vm vmRow, cluster config.Cluster, cfg map[string]any, node string) error {
	desiredStorage := strings.TrimSpace(cluster.TPM)
	if desiredStorage == "" {
		return nil
	}
	raw := stringFromMap(cfg, "tpmstate0", "")
	if raw == "" {
		return nil
	}
	currentStorage := storageKeyFromDisk(raw)
	if currentStorage == "" || currentStorage == desiredStorage {
		return nil
	}
	if err := w.ensureVMStopped(ctx, vm, node); err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "moving TPM state storage", "vmid", vm.VMID, "from", currentStorage, "to", desiredStorage)
	return w.pve.MoveDisk(ctx, vm.ClusterKey, node, vm.VMID, "tpmstate0", desiredStorage)
}

func (w *Worker) ensureVMStopped(ctx context.Context, vm vmRow, node string) error {
	status, err := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID)
	if err != nil {
		return err
	}
	if stringFromMap(status, "status", "") == "stopped" {
		return nil
	}
	if err := w.pve.ShutdownVM(ctx, vm.ClusterKey, node, vm.VMID); err != nil {
		if !isPowerTimeoutError(err) {
			return err
		}
		w.logger.WarnContext(ctx, "shutdown timed out before TPM reconfiguration, falling back to hard stop", "cluster", vm.ClusterKey, "vmid", vm.VMID, "error", err)
		if status, statusErr := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID); statusErr == nil && stringFromMap(status, "status", "") == "stopped" {
			return nil
		}
		return w.pve.StopVM(ctx, vm.ClusterKey, node, vm.VMID)
	}
	return nil
}

func tpmStateConfig(storage string, current string) string {
	value := strings.TrimSpace(storage) + ":0"
	if version := diskConfigOption(current, "version"); version != "" {
		value += ",version=" + version
	}
	return value
}

func diskConfigOption(raw string, key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	for _, part := range strings.Split(raw, ",") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		return strings.TrimSpace(value)
	}
	return ""
}

func normalizeSSHKeyList(values []string) ([]string, error) {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		line, err := normalizeSSHKeyLine(value)
		if err != nil {
			return nil, err
		}
		if line == "" {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		out = append(out, line)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeSSHKeyLine(value string) (string, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r", ""))
	if value == "" || strings.HasPrefix(value, "#") {
		return "", nil
	}
	pub, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(value))
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	if comment != "" {
		line += " " + comment
	}
	return line, nil
}

func canonicalSSHKeysConfigValue(raw string) (string, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\r", ""))
	if raw == "" {
		return "", nil
	}
	lines := strings.Split(raw, "\n")
	values := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if _, err := normalizeSSHKeyLine(line); err != nil && strings.Contains(line, "%") {
			if decoded, decErr := url.QueryUnescape(line); decErr == nil {
				line = decoded
			}
		}
		values = append(values, line)
	}
	normalized, err := normalizeSSHKeyList(values)
	if err != nil {
		return "", err
	}
	return strings.Join(normalized, "\n"), nil
}

func encodePVESSHKeys(value string) string {
	// PVE expects the sshkeys parameter value to be rawurlencoded, while the
	// HTTP client still applies the outer x-www-form-urlencoded encoding.
	return strictPercentEscape(value)
}

func strictPercentEscape(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

func parseJSONMap(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func normalizeBootOrder(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "", "order=scsi0;ide0", "scsi0;ide0":
		return "order=scsi0;ide0"
	case "order=ide0;scsi0", "ide0;scsi0":
		return "order=ide0;scsi0"
	default:
		return ""
	}
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case int:
		return t != 0
	case string:
		return t == "1" || strings.EqualFold(t, "true") || strings.EqualFold(t, "yes")
	default:
		return false
	}
}

func intFromMapAny(obj map[string]any, key string) int {
	if obj == nil {
		return 0
	}
	v, ok := obj[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	default:
		return 0
	}
}

func (w *Worker) resizeDisk(ctx context.Context, vm vmRow, prefer map[string]any, cfg map[string]any, node string) error {
	targetGB := intFrom(prefer, "disk_gb")
	if targetGB <= 0 {
		return fmt.Errorf("disk_gb is required")
	}
	diskKey, diskRaw := primaryDiskConfig(cfg)
	if diskKey == "" {
		return fmt.Errorf("cannot determine primary disk")
	}
	currentMiB := diskMiB(diskRaw)
	if currentMiB == 0 {
		return fmt.Errorf("cannot determine current %s size", diskKey)
	}
	targetMiB := targetGB * 1024
	if targetMiB < currentMiB {
		return fmt.Errorf("disk resize cannot shrink: current=%dMiB target=%dMiB", currentMiB, targetMiB)
	}
	return w.pve.ResizeDisk(ctx, vm.ClusterKey, node, vm.VMID, diskKey, targetMiB-currentMiB)
}

func (w *Worker) syncFirewall(ctx context.Context, vm vmRow, prefer map[string]any, bridge config.BridgeConfig, node string) error {
	sg, err := w.loadSecurityGroupConfig(ctx, stringFromMap(parseJSONMap(vm.ConfigJSON), "security_group_owner", vm.OwnerUsername), vm.SecurityGroupName)
	if err != nil {
		return err
	}
	var groups []string
	if boolFrom(prefer, "uestc_restricted") && w.config.Root.Cluster[vm.ClusterKey].Network.UESTC != "" {
		groups = append(groups, w.config.Root.Cluster[vm.ClusterKey].Network.UESTC)
	}
	ipfilter := append([]string{exactIPv4CIDR(vm.IP)}, bridge.IPFilter...)
	spec := pve.FirewallSpec{
		PolicyIn:  sg.PolicyIn,
		PolicyOut: sg.PolicyOut,
		Rules:     convertRules(sg.Rules),
		IPFilter:  ipfilter,
		Groups:    groups,
	}
	return w.pve.EnsureFirewall(ctx, vm.ClusterKey, node, vm.VMID, spec)
}

func (w *Worker) applyPower(ctx context.Context, vm vmRow, node string, power string) error {
	switch power {
	case "running":
		status, err := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID)
		if err != nil {
			return err
		}
		if stringFromMap(status, "status", "") == "running" {
			return nil
		}
		return w.pve.StartVM(ctx, vm.ClusterKey, node, vm.VMID)
	case "stopped":
		status, err := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID)
		if err != nil {
			return err
		}
		if stringFromMap(status, "status", "") == "stopped" {
			return nil
		}
		if err := w.pve.ShutdownVM(ctx, vm.ClusterKey, node, vm.VMID); err != nil {
			if !isPowerTimeoutError(err) {
				return err
			}
			w.logger.WarnContext(ctx, "shutdown timed out, falling back to hard stop", "cluster", vm.ClusterKey, "vmid", vm.VMID, "error", err)
			if status, statusErr := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID); statusErr == nil && stringFromMap(status, "status", "") == "stopped" {
				return nil
			}
			return w.pve.StopVM(ctx, vm.ClusterKey, node, vm.VMID)
		}
		return nil
	case "reboot":
		status, err := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID)
		if err != nil {
			return err
		}
		if stringFromMap(status, "status", "") != "running" {
			return nil
		}
		if err := w.pve.RebootVM(ctx, vm.ClusterKey, node, vm.VMID); err != nil {
			if !isPowerTimeoutError(err) {
				return err
			}
			w.logger.WarnContext(ctx, "reboot timed out, falling back to hard reset", "cluster", vm.ClusterKey, "vmid", vm.VMID, "error", err)
			if status, statusErr := w.pve.VMStatus(ctx, vm.ClusterKey, node, vm.VMID); statusErr == nil && stringFromMap(status, "status", "") == "running" {
				return nil
			}
			return w.pve.ResetVM(ctx, vm.ClusterKey, node, vm.VMID)
		}
		return nil
	case "", "unknown":
		return nil
	default:
		return fmt.Errorf("unknown power %q", power)
	}
}

func isPowerTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "got timeout") || strings.Contains(msg, "timed out") || strings.Contains(msg, "timeout")
}

func (w *Worker) syncDelete(ctx context.Context, vm vmRow, taskID int64, prefer map[string]any, payload map[string]any) error {
	if !vm.DeleteRequestedAt.Valid {
		return errTaskChanged
	}
	if err := w.checkDeletion(ctx, vm, taskID, false); err != nil {
		return err
	}
	node, exists, err := w.deletion.FindVMNode(ctx, vm.ClusterKey, vm.VMID)
	if err != nil {
		return err
	}
	if !exists {
		if err := w.beginCleanup(ctx, vm, taskID); err != nil {
			return err
		}
		return w.markDeleted(ctx, vm)
	}
	if err := w.checkDeletion(ctx, vm, taskID, false); err != nil {
		return err
	}
	if err := w.deletion.ShutdownVM(ctx, vm.ClusterKey, node, vm.VMID); err != nil {
		if isPowerTimeoutError(err) {
			w.logger.WarnContext(ctx, "shutdown before delete timed out, falling back to hard stop", "id", vm.ID, "error", err)
			if stopErr := w.deletion.StopVM(ctx, vm.ClusterKey, node, vm.VMID); stopErr != nil {
				w.logger.WarnContext(ctx, "hard stop before delete failed", "id", vm.ID, "error", stopErr)
			}
		} else {
			w.logger.WarnContext(ctx, "shutdown before delete failed", "id", vm.ID, "error", err)
		}
	}
	execAt := deleteExecuteAfterForTask(vm, prefer, payload)
	deleteAt, err := parseTime(execAt)
	if err != nil {
		return fmt.Errorf("invalid delete_execute_after: %w", err)
	}
	if time.Now().Before(deleteAt) {
		return w.markDeletePending(ctx, vm, map[string]any{
			"intent":               "delete_pending",
			"power":                "stopped",
			"node":                 node,
			"vmid":                 vm.VMID,
			"delete_execute_after": deleteAt.Format(time.RFC3339Nano),
			"last_synced_at":       timestamp(),
		})
	}
	// A committed marker, not the task status, permanently closes the restore window.
	if err := w.beginCleanup(ctx, vm, taskID); err != nil {
		return err
	}
	if err := w.cleanupDeletionArtifacts(ctx, vm, node); err != nil {
		return err
	}
	if err := w.checkDeletion(ctx, vm, taskID, true); err != nil {
		return err
	}
	if err := w.deletion.DeleteVM(ctx, vm.ClusterKey, node, vm.VMID); err != nil {
		return err
	}
	if err := w.markDeleted(ctx, vm); err != nil {
		return err
	}
	if err := w.cancelOutstandingVMTasks(ctx, vm.ID); err != nil {
		w.logger.WarnContext(ctx, "cancel outstanding vm tasks failed after delete", "id", vm.ID, "error", err)
	}
	return nil
}

func deleteExecuteAfterForTask(vm vmRow, prefer map[string]any, payload map[string]any) string {
	if payload != nil && !boolFromMapAny(payload, "immediate") && !boolFromMapAny(payload, "expired") {
		if execAt, _ := payload["execute_after"].(string); execAt != "" {
			return execAt
		}
	}
	if vm.DeleteExecuteAfter.Valid && vm.DeleteExecuteAfter.String != "" {
		return vm.DeleteExecuteAfter.String
	}
	execAt, _ := prefer["delete_execute_after"].(string)
	return execAt
}

func boolFromMapAny(obj map[string]any, key string) bool {
	if obj == nil {
		return false
	}
	switch v := obj[key].(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
	default:
		return false
	}
}

func (w *Worker) cleanupDeletionArtifacts(ctx context.Context, vm vmRow, node string) error {
	if err := w.removeSnapshots(ctx, vm, node); err != nil {
		return err
	}
	if err := w.removeBackups(ctx, vm, node); err != nil {
		return err
	}
	return nil
}

func (w *Worker) removeSnapshots(ctx context.Context, vm vmRow, node string) error {
	snaps, err := w.deletion.ListVMSnapshots(ctx, vm.ClusterKey, node, vm.VMID)
	if err != nil {
		return err
	}
	for _, snap := range snaps {
		if snap.Name == "" || snap.Name == "current" {
			continue
		}
		if err := w.deletion.DeleteVMSnapshot(ctx, vm.ClusterKey, node, vm.VMID, snap.Name); err != nil {
			return fmt.Errorf("delete snapshot %s: %w", snap.Name, err)
		}
	}
	return nil
}

func (w *Worker) removeBackups(ctx context.Context, vm vmRow, node string) error {
	storages, err := w.deletion.ListBackupStorages(ctx, vm.ClusterKey, node)
	if err != nil {
		return err
	}
	for _, storage := range storages {
		items, err := w.deletion.ListStorageContent(ctx, vm.ClusterKey, node, storage.Name, vm.VMID, "backup")
		if err != nil {
			if isIgnorableBackupScanError(err) {
				continue
			}
			return fmt.Errorf("storage %s: %w", storage.Name, err)
		}
		for _, item := range items {
			if item.VMID != vm.VMID || item.VolID == "" {
				continue
			}
			if err := w.deletion.DeleteStorageContent(ctx, vm.ClusterKey, node, storage.Name, item.VolID); err != nil {
				return fmt.Errorf("delete backup %s/%s: %w", storage.Name, item.VolID, err)
			}
		}
	}
	return nil
}

func (w *Worker) syncNodeMetrics(ctx context.Context) error {
	now := timestamp()
	var errs []error
	for clusterKey, cluster := range w.config.Root.Cluster {
		nodes := clusterNodes(cluster)
		if len(nodes) == 0 {
			continue
		}
		for _, node := range nodes {
			status, err := w.pve.GetNodeStatus(ctx, clusterKey, node)
			if err != nil {
				errs = append(errs, fmt.Errorf("cluster %s node %s: %w", clusterKey, node, err))
				continue
			}
			if err := w.recordNodeMetric(ctx, clusterKey, node, status, now); err != nil {
				errs = append(errs, fmt.Errorf("cluster %s node %s: %w", clusterKey, node, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (w *Worker) syncVMMetrics(ctx context.Context) error {
	rows, err := w.db.QueryContext(ctx, `
		SELECT id, cluster_key, vmid, node
		FROM vms
		WHERE deleted_at IS NULL AND node IS NOT NULL AND node <> ''
		ORDER BY cluster_key, vmid
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type metricVM struct {
		id         int64
		clusterKey string
		vmid       int
		node       string
	}
	vms := make([]metricVM, 0)
	for rows.Next() {
		var vm metricVM
		if err := rows.Scan(&vm.id, &vm.clusterKey, &vm.vmid, &vm.node); err != nil {
			return err
		}
		vms = append(vms, vm)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	now := timestamp()
	var errs []error
	for _, vm := range vms {
		points, err := w.pve.VMRRDData(ctx, vm.clusterKey, vm.node, vm.vmid, "month", "MAX")
		if err != nil {
			errs = append(errs, fmt.Errorf("cluster %s node %s vmid %d: %w", vm.clusterKey, vm.node, vm.vmid, err))
			continue
		}
		metrics := vmMetricsFromRRD(points)
		if err := w.replaceVMMetrics(ctx, vm.id, metrics, now); err != nil {
			errs = append(errs, fmt.Errorf("cluster %s node %s vmid %d: %w", vm.clusterKey, vm.node, vm.vmid, err))
			continue
		}
		w.logger.InfoContext(ctx, "vm metrics scanned", "cluster", vm.clusterKey, "node", vm.node, "vmid", vm.vmid, "count", len(metrics))
	}
	return errors.Join(errs...)
}

func vmMetricsFromRRD(points []pve.VMRRDPoint) []vmMetricPoint {
	metrics := make([]vmMetricPoint, 0, len(points))
	for _, point := range points {
		if point.Time <= 0 {
			continue
		}
		memory := 0.0
		if point.MaxMem > 0 {
			memory = point.Mem / point.MaxMem
		}
		metrics = append(metrics, vmMetricPoint{
			Time:      time.Unix(point.Time, 0).UTC().Format(time.RFC3339),
			CPU:       point.CPU,
			Memory:    memory,
			DiskRead:  point.DiskRead,
			DiskWrite: point.DiskWrite,
			DiskIO:    point.DiskRead + point.DiskWrite,
			Network:   point.NetIn + point.NetOut,
		})
	}
	return metrics
}

type vmMetricsSummary struct {
	Samples int
	CPU     float64
	Memory  float64
	DiskIO  float64
	Network float64
}

func summarizeVMMetricPoints(points []vmMetricPoint) (vmMetricsSummary, bool) {
	if len(points) == 0 {
		return vmMetricsSummary{}, false
	}
	var cpuSum, memorySum, diskIOSum, networkSum float64
	for _, point := range points {
		cpuSum += point.CPU
		memorySum += point.Memory
		diskIOSum += point.DiskIO
		networkSum += point.Network
	}
	samples := len(points)
	count := float64(samples)
	return vmMetricsSummary{
		Samples: samples,
		CPU:     cpuSum / count,
		Memory:  memorySum / count,
		DiskIO:  diskIOSum / count,
		Network: networkSum / count,
	}, true
}

func (w *Worker) replaceVMMetrics(ctx context.Context, vmID int64, metrics []vmMetricPoint, now string) error {
	data, err := json.Marshal(metrics)
	if err != nil {
		return err
	}
	var samples, cpu, memory, diskIO, network any
	if summary, ok := summarizeVMMetricPoints(metrics); ok {
		samples = summary.Samples
		cpu = summary.CPU
		memory = summary.Memory
		diskIO = summary.DiskIO
		network = summary.Network
	}
	_, err = w.db.ExecContext(ctx, `
		UPDATE vms
		SET metrics_json = $1, metrics_samples = $2, metrics_cpu = $3, metrics_memory = $4,
		    metrics_disk_io = $5, metrics_network = $6, updated_at = $7
		WHERE id = $8
	`, string(data), samples, cpu, memory, diskIO, network, now, vmID)
	return err
}

func clusterNodes(cluster config.Cluster) []string {
	return uniqueStrings(flattenCPUNodeLists(cluster))
}

func flattenCPUNodeLists(cluster config.Cluster) []string {
	out := make([]string, 0)
	for _, cpu := range cluster.CPU {
		out = append(out, cpu.Node...)
	}
	return out
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func nodeCPUPercent(status pve.NodeStatus) float64 {
	if status.MaxCPU <= 0 {
		return 0
	}
	return status.CPU * 100
}

func nodeMemRatio(status pve.NodeStatus) float64 {
	if status.MaxMem <= 0 {
		return 0
	}
	return float64(status.Mem) / float64(status.MaxMem)
}

func (w *Worker) recordNodeMetric(ctx context.Context, clusterKey, node string, status pve.NodeStatus, now string) error {
	cpuRatio := nodeCPUPercent(status) / 100.0
	memRatio := nodeMemRatio(status)
	_, err := w.db.ExecContext(ctx, `
		INSERT INTO node_metrics(cluster_key, node, cpu_ratio, mem_ratio, recorded_at, created_at)
		VALUES($1,$2,$3,$4,$5,$6)
	`, clusterKey, node, cpuRatio, memRatio, now, now)
	return err
}

func (w *Worker) loadSecurityGroupConfig(ctx context.Context, owner, name string) (securityGroupConfig, error) {
	var raw, policyIn, policyOut string
	if err := w.db.QueryRowContext(ctx, `
		SELECT rules_json, policy_in, policy_out
		FROM security_groups
		WHERE owner_username = $1 AND name = $2
	`, owner, name).Scan(&raw, &policyIn, &policyOut); err != nil {
		return securityGroupConfig{}, err
	}
	var rules []securityRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return securityGroupConfig{}, err
	}
	return securityGroupConfig{
		PolicyIn:  normalizeFirewallPolicy(policyIn),
		PolicyOut: normalizeFirewallPolicy(policyOut),
		Rules:     rules,
	}, nil
}

func (w *Worker) upsertTemplate(ctx context.Context, tpl templateRecord, now string) error {
	var id int64
	err := w.db.QueryRowContext(ctx, `
		SELECT id
		FROM templates
		WHERE cluster_key = $1 AND template_vmid = $2
	`, tpl.ClusterKey, tpl.TemplateVMID).Scan(&id)
	if err == sql.ErrNoRows {
		_, err = w.db.ExecContext(ctx, `
			INSERT INTO templates(cluster_key, template_vmid, name, description, os_type, real_status_json, last_seen_at, created_at, updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		`, tpl.ClusterKey, tpl.TemplateVMID, tpl.Name, tpl.Description, tpl.OSType, tpl.RealStatus, now, now, now)
		return err
	}
	if err != nil {
		return err
	}
	_, err = w.db.ExecContext(ctx, `
		UPDATE templates
		SET name = $1, description = $2, os_type = $3, real_status_json = $4, last_seen_at = $5, updated_at = $6
		WHERE id = $7
	`, tpl.Name, tpl.Description, tpl.OSType, tpl.RealStatus, now, now, id)
	return err
}

func (w *Worker) upsertUnmanagedVM(ctx context.Context, clusterKey string, resource pve.Resource, now string) error {
	var id int64
	var managed bool
	err := w.db.QueryRowContext(ctx, `
		SELECT id, managed
		FROM vms
		WHERE cluster_key = $1 AND vmid = $2 AND deleted_at IS NULL
	`, clusterKey, resource.VMID).Scan(&id, &managed)
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	name := resource.Name
	if name == "" {
		name = fmt.Sprintf("pve-%d", resource.VMID)
	}
	cfg := map[string]any{
		"source": "pve-scan",
		"node":   resource.Node,
		"name":   name,
	}
	if rawCfg, cfgErr := w.pve.GetVMConfig(ctx, clusterKey, resource.Node, resource.VMID); cfgErr == nil {
		for k, v := range unmanagedConfigSnapshot(rawCfg) {
			cfg[k] = v
		}
	} else {
		w.logger.WarnContext(ctx, "skip unmanaged vm config scan", "cluster", clusterKey, "node", resource.Node, "vmid", resource.VMID, "error", cfgErr)
	}
	real, _ := json.Marshal(map[string]any{
		"intent":          "unmanaged",
		"power":           resource.Status,
		"node":            resource.Node,
		"vmid":            resource.VMID,
		"name":            name,
		"last_seen_at":    now,
		"source":          "pve-scan",
		"pve_resource_id": resource.ID,
	})

	if err == nil {
		if managed {
			return nil
		}
		cfgJSON, _ := json.Marshal(cfg)
		_, err = w.db.ExecContext(ctx, `
			UPDATE vms
			SET vmname = $1, ip = $2, node = $3, target_node = $4, config_json = $5, real_status_json = $6, sync_state = 'unmanaged', sync_error = NULL, updated_at = $7
			WHERE id = $8 AND managed=0 AND deleted_at IS NULL
		`, name, stringFromMap(cfg, "ip", ""), resource.Node, resource.Node, string(cfgJSON), string(real), now, id)
		return err
	}

	cfgJSON, _ := json.Marshal(cfg)
	prefer, _ := json.Marshal(map[string]any{
		"intent": "unmanaged",
	})
	_, err = w.db.ExecContext(ctx, `
		INSERT INTO vms(
			owner_username, cluster_key, vmid, vmname, ip, node, target_node, password,
			sshkeys_json, shared_usernames_json, security_group_name, uestc_restricted,
			config_json, prefer_status_json, real_status_json, sync_state, version,
			created_at, updated_at, managed
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		`, "__pve_unmanaged__", clusterKey, resource.VMID, name, stringFromMap(cfg, "ip", ""), resource.Node, resource.Node, "", "[]", "[]", "", 0, string(cfgJSON), string(prefer), string(real), "unmanaged", 1, now, now, 0)
	return err
}

func (w *Worker) markMissingUnmanagedVMsDeleted(ctx context.Context, clusterKey string, seenVMIDs []int, now string) (int64, error) {
	seen := make(map[int]struct{}, len(seenVMIDs))
	for _, vmid := range seenVMIDs {
		seen[vmid] = struct{}{}
	}
	rows, err := w.db.QueryContext(ctx, `
		SELECT id, vmid, real_status_json
		FROM vms
		WHERE cluster_key = $1
		  AND managed = 0
		  AND deleted_at IS NULL
	`, clusterKey)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type missingVM struct {
		id      int64
		vmid    int
		realRaw string
	}
	missing := make([]missingVM, 0)
	for rows.Next() {
		var vm missingVM
		if err := rows.Scan(&vm.id, &vm.vmid, &vm.realRaw); err != nil {
			return 0, err
		}
		if _, ok := seen[vm.vmid]; ok {
			continue
		}
		missing = append(missing, vm)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, vm := range missing {
		real := map[string]any{}
		_ = json.Unmarshal([]byte(vm.realRaw), &real)
		real["intent"] = "unmanaged_deleted"
		real["power"] = "deleted"
		real["last_seen_missing_at"] = now
		real["last_synced_at"] = now
		data, _ := json.Marshal(real)
		if _, err := w.db.ExecContext(ctx, `
			UPDATE vms
			SET deleted_at = $1,
			    real_status_json = $2,
			    sync_state = 'synced',
			    sync_error = NULL,
			    updated_at = $3
			WHERE id = $4
			  AND managed = 0
			  AND deleted_at IS NULL
		`, now, string(data), now, vm.id); err != nil {
			return 0, err
		}
	}
	return int64(len(missing)), nil
}

func (w *Worker) markSynced(ctx context.Context, vm vmRow, real map[string]any) error {
	data, _ := json.Marshal(real)
	_, err := w.control().ExecContext(ctx, `
		UPDATE vms
		SET real_status_json = $1, sync_state = 'synced', sync_error = NULL, updated_at = $2
		WHERE id = $3 AND version=$4 AND deleted_at IS NULL AND delete_requested_at IS NULL
	`, string(data), timestamp(), vm.ID, vm.Version)
	return err
}

func (w *Worker) markPasswordSynced(ctx context.Context, vm vmRow) error {
	// Do not acknowledge a different password written during the PVE call.
	_, err := w.control().ExecContext(ctx, `
 UPDATE vms SET config_json=jsonb_set(config_json::jsonb,'{password_synced}','true')::text,updated_at=$1
 WHERE id=$2 AND version=$3 AND deleted_at IS NULL AND delete_requested_at IS NULL`, timestamp(), vm.ID, vm.Version)
	return err
}

func (w *Worker) markNode(ctx context.Context, vm vmRow, node string) error {
	if node == "" {
		return nil
	}
	_, err := w.control().ExecContext(ctx, `
		UPDATE vms
		SET node = $1, updated_at = $2
		WHERE id = $3 AND version=$4 AND deleted_at IS NULL AND delete_requested_at IS NULL
	`, node, timestamp(), vm.ID, vm.Version)
	return err
}

func (w *Worker) markDeletePending(ctx context.Context, vm vmRow, real map[string]any) error {
	data, _ := json.Marshal(real)
	return requireUpdate(w.control().ExecContext(ctx, `
		UPDATE vms
		SET real_status_json = $1, sync_state = 'deleting', sync_error = NULL, updated_at = $2
		WHERE id = $3 AND version = $4 AND deleted_at IS NULL AND delete_requested_at IS NOT NULL AND delete_started_at IS NULL
	`, string(data), timestamp(), vm.ID, vm.Version))
}

func (w *Worker) markFailed(ctx context.Context, vm vmRow, message string) error {
	return requireUpdate(w.control().ExecContext(ctx, `
		UPDATE vms
		SET sync_state = 'failed', sync_error = $1, updated_at = $2
		WHERE id = $3 AND version = $4 AND deleted_at IS NULL
	`, message, timestamp(), vm.ID, vm.Version))
}

func (w *Worker) markDeleted(ctx context.Context, vm vmRow) error {
	now := timestamp()
	real, _ := json.Marshal(map[string]any{
		"intent":         "absent",
		"power":          "deleted",
		"last_synced_at": now,
	})
	return requireUpdate(w.control().ExecContext(ctx, `
		UPDATE vms
		SET deleted_at = $1, real_status_json = $2, sync_state = 'synced', sync_error = NULL, updated_at = $3
		WHERE id = $4 AND version = $5 AND deleted_at IS NULL AND delete_started_at IS NOT NULL
	`, now, string(real), now, vm.ID, vm.Version))
}

func (w *Worker) cancelOutstandingVMTasks(ctx context.Context, vmID int64) error {
	now := timestamp()
	_, err := w.control().ExecContext(ctx, `
		UPDATE vm_tasks
		SET status = 'canceled', updated_at = $1
		WHERE vm_id = $2
		  AND status NOT IN ('done', 'canceled', 'running')
	`, now, vmID)
	return err
}

func parseJSONStrings(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func convertRules(rules []securityRule) []pve.SecurityRule {
	out := make([]pve.SecurityRule, 0, len(rules))
	for _, rule := range rules {
		out = append(out, pve.SecurityRule{
			Direction: rule.Direction,
			Action:    normalizeFirewallAction(rule.Action),
			Ethertype: rule.Ethertype,
			Protocol:  rule.Protocol,
			CIDR:      rule.CIDR,
			PortStart: rule.PortStart,
			PortEnd:   rule.PortEnd,
		})
	}
	return out
}

func normalizeFirewallAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "accept":
		return "accept"
	case "drop":
		return "drop"
	default:
		return strings.ToLower(strings.TrimSpace(action))
	}
}

func normalizeFirewallPolicy(policy string) string {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "", "accept":
		return "ACCEPT"
	case "drop":
		return "DROP"
	default:
		return strings.ToUpper(strings.TrimSpace(policy))
	}
}

func stringFrom(obj map[string]any, key, fallback string) string {
	if v, ok := obj[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func intFrom(obj map[string]any, key string) int {
	v, ok := obj[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	default:
		return 0
	}
}

func boolFrom(obj map[string]any, key string) bool {
	v, ok := obj[key]
	if !ok {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	case float64:
		return b != 0
	case string:
		return b == "1" || strings.EqualFold(b, "true") || strings.EqualFold(b, "yes")
	default:
		return false
	}
}

func stringFromMap(obj map[string]any, key, fallback string) string {
	if v, ok := obj[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func rewriteNet0(raw any, bridge string) string {
	current, _ := raw.(string)
	if current == "" {
		return ""
	}
	parts := strings.Split(current, ",")
	seenBridge := false
	seenFirewall := false
	for i, part := range parts {
		if strings.HasPrefix(part, "bridge=") {
			parts[i] = "bridge=" + bridge
			seenBridge = true
		}
		if strings.HasPrefix(part, "firewall=") {
			parts[i] = "firewall=1"
			seenFirewall = true
		}
	}
	if !seenBridge {
		parts = append(parts, "bridge="+bridge)
	}
	if !seenFirewall {
		parts = append(parts, "firewall=1")
	}
	return strings.Join(parts, ",")
}

var sizeRE = regexp.MustCompile(`(?i)\bsize=([0-9]+(?:\.[0-9]+)?)([KMGTP]?)\b`)

func primaryDiskConfig(cfg map[string]any) (string, string) {
	for _, key := range []string{"scsi0", "virtio0", "sata0", "ide0"} {
		if raw, ok := cfg[key]; ok {
			value, _ := raw.(string)
			if value == "" {
				continue
			}
			if strings.Contains(value, "media=cdrom") {
				continue
			}
			return key, value
		}
	}
	for _, key := range []string{"scsi0", "virtio0", "sata0", "ide0"} {
		if raw, ok := cfg[key]; ok {
			value, _ := raw.(string)
			if value == "" || strings.Contains(value, "media=cdrom") {
				continue
			}
			return key, value
		}
	}
	return "", ""
}

func unmanagedConfigSnapshot(cfg map[string]any) map[string]any {
	snapshot := map[string]any{}
	if cfg == nil {
		return snapshot
	}
	if cpu := stringFromMap(cfg, "cpu", ""); cpu != "" {
		snapshot["pve_cpu"] = cpu
	}
	if cores := intFromMapAny(cfg, "cores"); cores > 0 {
		snapshot["cpu_cores"] = cores
	}
	if memoryMiB := intFromMapAny(cfg, "memory"); memoryMiB > 0 {
		snapshot["memory_gb"] = int(math.Ceil(float64(memoryMiB) / 1024))
	}
	if boot := stringFromMap(cfg, "boot", ""); boot != "" {
		snapshot["boot_order"] = boot
	}
	if diskKey, diskRaw := primaryDiskConfig(cfg); diskKey != "" {
		snapshot["primary_disk_key"] = diskKey
		if storageKey := storageKeyFromDisk(diskRaw); storageKey != "" {
			snapshot["storage_key"] = storageKey
		}
		if diskSizeMiB := diskMiB(diskRaw); diskSizeMiB > 0 {
			snapshot["primary_disk_mib"] = diskSizeMiB
			snapshot["disk_gb_current"] = int(math.Ceil(float64(diskSizeMiB) / 1024))
		}
	}
	if net0 := stringFromMap(cfg, "net0", ""); net0 != "" {
		if bridge := bridgeFromNet0(net0); bridge != "" {
			snapshot["bridge_key"] = bridge
		}
	}
	if ip := ipv4FromIPConfig(stringFromMap(cfg, "ipconfig0", "")); ip != "" {
		snapshot["ip"] = ip
	}
	return snapshot
}

func diskMiB(raw any) int {
	value, _ := raw.(string)
	match := sizeRE.FindStringSubmatch(value)
	if len(match) != 3 {
		return 0
	}
	n, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(match[2]) {
	case "T":
		n *= 1024 * 1024
	case "G", "":
		n *= 1024
	case "M":
		// already in MiB
	case "K":
		n /= 1024
	default:
		return 0
	}
	return int(math.Round(n))
}

func storageKeyFromDisk(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.SplitN(raw, ":", 2)
	if len(parts) != 2 {
		return ""
	}
	return strings.TrimSpace(parts[0])
}

func bridgeFromNet0(raw string) string {
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "bridge=") {
			return strings.TrimSpace(strings.TrimPrefix(part, "bridge="))
		}
	}
	return ""
}

func ipv4FromIPConfig(raw string) string {
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "ip=") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(part, "ip="))
		if value == "" || strings.EqualFold(value, "dhcp") || strings.EqualFold(value, "auto") {
			return ""
		}
		return value
	}
	return ""
}

func exactIPv4CIDR(ipWithCIDR string) string {
	ip, _, err := net.ParseCIDR(ipWithCIDR)
	if err != nil {
		ip = net.ParseIP(strings.Split(ipWithCIDR, "/")[0])
	}
	if ip == nil {
		return ipWithCIDR
	}
	return ip.String() + "/32"
}

func parseTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, value)
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func isIgnorableBackupScanError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unsupported") ||
		strings.Contains(msg, "not configured") ||
		strings.Contains(msg, "content type") ||
		strings.Contains(msg, "not implemented") ||
		strings.Contains(msg, "status 501")
}

func userPoolID(username string) string {
	return fmt.Sprintf("user_%s_pool", username)
}
