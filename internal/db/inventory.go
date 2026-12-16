package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const InventoryInterval = 10 * time.Minute
const InventoryRetry = time.Minute

// Manual requests and the Worker share a transaction lock so that a scheduled
// scan and a button click cannot enqueue competing scans.
func QueueInventory(ctx context.Context, database *sql.DB, requestedBy string) (int64, bool, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(18276,2)"); err != nil {
		return 0, false, err
	}
	var id int64
	var status string
	var finished sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT id,status,finished_at::timestamptz FROM maintenance_tasks
 WHERE kind='inventory_scan' ORDER BY (status IN ('pending','running')) DESC,id DESC LIMIT 1`).Scan(&id, &status, &finished)
	if err != nil && err != sql.ErrNoRows {
		return 0, false, err
	}
	if status == "pending" || status == "running" {
		return id, false, nil
	}
	interval := InventoryInterval
	if status == "failed" || requestedBy != "" {
		interval = InventoryRetry
	}
	if finished.Valid && time.Since(finished.Time) < interval {
		return id, false, nil
	}
	payload := "{}"
	if requestedBy != "" {
		raw, _ := json.Marshal(map[string]string{"requested_by": requestedBy})
		payload = string(raw)
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO maintenance_tasks(kind,payload_json,status,created_at,updated_at)
 VALUES('inventory_scan',$1,'pending',$2,$2) RETURNING id`, payload, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&id)
	if err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}
