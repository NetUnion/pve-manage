package api

import (
	"net/http"
	"time"

	dbstore "github.com/NetUnion/pve-manage/internal/db"
)

func (s *Server) handleAdminListMaintenanceTasks(w http.ResponseWriter, r *http.Request) {
	items, err := s.loadMaintenanceTasks(r.Context())
	if err != nil {
		s.jsonError(w, 500, "cannot load maintenance tasks")
		return
	}
	// History is capped at 50 rows. Compute the full rolling day independently.
	var succeeded, failed int
	err = s.db.QueryRowContext(r.Context(), `SELECT count(*) FILTER (WHERE status='done'),count(*) FILTER (WHERE status='failed')
 FROM maintenance_tasks WHERE kind='inventory_scan' AND finished_at::timestamptz >= now()-interval '24 hours'`).Scan(&succeeded, &failed)
	if err != nil {
		s.jsonError(w, 500, "cannot load inventory statistics")
		return
	}
	var next *time.Time
	for _, task := range items {
		if task.Kind != "inventory_scan" {
			continue
		}
		if task.FinishedAt != nil {
			if when, err := time.Parse(time.RFC3339Nano, *task.FinishedAt); err == nil {
				interval := dbstore.InventoryInterval
				if task.Status == "failed" {
					interval = dbstore.InventoryRetry
				}
				due := when.Add(interval)
				next = &due
			}
		}
		break
	}
	writeJSON(w, 200, map[string]any{"items": items, "inventory": map[string]any{"succeeded": succeeded, "failed": failed, "next_at": next}})
}

func (s *Server) handleAdminScan(w http.ResponseWriter, r *http.Request) {
	user, err := s.requireAdmin(r)
	if err != nil {
		s.jsonError(w, 403, "permission denied")
		return
	}
	id, created, err := dbstore.QueueInventory(r.Context(), s.db, user.Username)
	if err != nil {
		s.jsonError(w, 500, "cannot enqueue inventory scan")
		return
	}
	status := http.StatusAccepted
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"id": id, "created": created})
}
