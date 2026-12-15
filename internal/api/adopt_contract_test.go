package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NetUnion/pve-manage/internal/config"
)

func contractLimitedRoot() config.Root {
	return config.Root{
		Cluster: map[string]config.Cluster{
			"alpha": {
				Name: "Alpha", Limit: 100, StartVMID: 1000,
				CPU:     map[string]config.CPUClass{"small": {Name: "Small", Limit: 1, MemoryLimit: 2}},
				Storage: map[string]config.StorageClass{"local": {Name: "Local", Limit: 20}},
				Network: config.NetworkConfig{Bridge: map[string]config.BridgeConfig{
					"vmbr0": {
						IPv4: config.IPv4Config{Type: "static", StartIP: "10.0.0.1", CIDR: 24, Gateway: "10.0.0.1"},
						IPv6: config.IPv6Config{Type: "slaac"},
					},
				}},
			},
		},
		User: config.UserConfig{Limit: map[string]config.UserLimit{
			"limited": {Number: 1, CPU: 1, Memory: 2, Storage: 20, SecurityGroup: 10, UESTC: "choose"},
		}},
	}
}

func TestContractPatchVMQuotaExempt(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `UPDATE users SET groups_json = '["limited"]' WHERE username = 'alice'`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) {
		cfg.Root = contractLimitedRoot()
	})
	if err != nil {
		t.Fatal(err)
	}
	patch := func(vmID int64, username string, quotaExempt bool) *httptest.ResponseRecorder {
		body, marshalErr := json.Marshal(map[string]any{"quota_exempt": quotaExempt})
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/vms/%d", vmID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(f.cookie(username))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	forbidden := patch(f.ids[contractBobSharedAlice], "alice", true)
	contractRequireStatus(t, forbidden, http.StatusForbidden)

	enabled := patch(f.ids[contractAliceBeta], "admin", true)
	contractRequireStatus(t, enabled, http.StatusOK)
	var updated contractVM
	if err := json.Unmarshal(enabled.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.QuotaExempt {
		t.Fatal("enabling quota_exempt did not change the response")
	}
	for name, raw := range map[string]json.RawMessage{"config": updated.Config, "prefer_status": updated.PreferStatus} {
		var snapshot struct {
			QuotaExempt bool `json:"quota_exempt"`
		}
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			t.Fatal(err)
		}
		if !snapshot.QuotaExempt {
			t.Fatalf("%s snapshot lost quota_exempt: %s", name, string(raw))
		}
	}

	blocked := patch(f.ids[contractAliceAlpha], "admin", false)
	contractRequireStatus(t, blocked, http.StatusBadRequest)
	var persisted int
	if err := f.db.QueryRowContext(t.Context(), `SELECT quota_exempt FROM vms WHERE id = $1`, f.ids[contractAliceAlpha]).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if persisted != 1 {
		t.Fatalf("quota-exempt VM was changed to %d despite exceeding target quota", persisted)
	}
}

func TestContractAdminAdoptQuotaExempt(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `UPDATE users SET groups_json = '["limited"]' WHERE username = 'carol'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(t.Context(), `
		INSERT INTO security_groups(owner_username, name, rules_json, policy_in, policy_out, created_at, updated_at)
		VALUES('carol', 'carol-sg', '[]', 'accept', 'accept', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z')
	`); err != nil {
		t.Fatal(err)
	}

	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) {
		cfg.Root = contractLimitedRoot()
	})
	if err != nil {
		t.Fatal(err)
	}

	payload := map[string]any{
		"owner_username": "carol", "vmname": "adopted-large", "ip": "10.0.0.121/24",
		"cpu_key": "small", "cpu_cores": 2, "memory_gb": 4,
		"storage_key": "local", "disk_gb": 40, "bridge_key": "vmbr0", "boot_order": "order=scsi0;ide0",
		"ssh_key_ids": []int{}, "shared_usernames": []string{}, "security_group_owner": "carol",
		"security_group_name": "carol-sg", "uestc_restricted": false, "power": "stopped",
	}
	adopt := func(vmID int64, quotaExempt bool) *httptest.ResponseRecorder {
		payload["quota_exempt"] = quotaExempt
		body, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/admin/vms/%d/adopt", vmID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(f.cookie("admin"))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	blocked := adopt(f.ids[contractAliceUnmanaged], false)
	contractRequireStatus(t, blocked, http.StatusBadRequest)
	var managed int
	if err := f.db.QueryRowContext(t.Context(), `SELECT managed FROM vms WHERE id = $1`, f.ids[contractAliceUnmanaged]).Scan(&managed); err != nil {
		t.Fatal(err)
	}
	if managed != 0 {
		t.Fatal("rejected adoption changed managed state")
	}

	rec := adopt(f.ids[contractBobUnmanaged], true)
	contractRequireStatus(t, rec, http.StatusOK)
	var adopted contractVM
	if err := json.Unmarshal(rec.Body.Bytes(), &adopted); err != nil {
		t.Fatal(err)
	}
	if !adopted.Managed || !adopted.QuotaExempt || adopted.OwnerUsername != "carol" {
		t.Fatalf("unexpected adopted VM: %+v", adopted)
	}
	for name, raw := range map[string]json.RawMessage{"config": adopted.Config, "prefer_status": adopted.PreferStatus} {
		var snapshot struct {
			QuotaExempt bool `json:"quota_exempt"`
		}
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			t.Fatal(err)
		}
		if !snapshot.QuotaExempt {
			t.Fatalf("%s snapshot lost quota_exempt: %s", name, string(raw))
		}
	}
	var persisted int
	if err := f.db.QueryRowContext(t.Context(), `SELECT quota_exempt FROM vms WHERE id = $1`, f.ids[contractBobUnmanaged]).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if persisted != 1 {
		t.Fatalf("persisted quota_exempt = %d, want 1", persisted)
	}
}
