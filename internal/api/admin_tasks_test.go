package api

import (
	"encoding/json"
	"testing"
	"time"
)

func TestInventoryRequestsAndDailyStats(t *testing.T) {
	f := newContractFixture(t)
	const path = "/api/admin/maintenance-tasks"
	const trigger = path + "/inventory-scan"
	for _, method := range []string{"GET", "POST"} {
		target := path
		if method == "POST" {
			target = trigger
		}
		contractRequireStatus(t, f.request(method, target, ""), 401)
		contractRequireStatus(t, f.request(method, target, "alice"), 403)
	}
	now := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano)
	if _, err := f.db.Exec(`INSERT INTO maintenance_tasks(kind,payload_json,status,created_at,updated_at,finished_at)
 SELECT 'inventory_scan','{}',CASE WHEN n=1 THEN 'failed' ELSE 'done' END,$1,$1,$1 FROM generate_series(1,60)n`, now); err != nil {
		t.Fatal(err)
	}
	requests := make([]quotaConcurrencyRequest, 8)
	for i := range requests {
		requests[i] = quotaConcurrencyRequest{path: trigger, username: "admin", method: "POST"}
	}
	requireOneQuotaConcurrencyStatus(t, runQuotaConcurrencyRequests(t, f, f.handler, requests), 202, 200)
	res := f.request("GET", path, "admin")
	contractRequireStatus(t, res, 200)
	var data struct {
		Items     []maintenanceTaskSummary
		Inventory struct{ Succeeded, Failed int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Items) != 50 || data.Inventory.Succeeded != 59 || data.Inventory.Failed != 1 || data.Items[0].Status != "pending" {
		t.Fatalf("items %d, inventory %+v", len(data.Items), data.Inventory)
	}
	var payload map[string]string
	if err := json.Unmarshal(data.Items[0].Payload, &payload); err != nil || payload["requested_by"] != "admin" {
		t.Fatal(err, payload)
	}
}
