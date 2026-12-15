package api

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
)

func allocationFixture(t *testing.T) *contractFixture {
	t.Helper()
	f := newContractFixture(t)
	if _, err := f.db.Exec(`INSERT INTO security_groups(owner_username,name,rules_json,policy_in,policy_out,created_at,updated_at) VALUES('carol','alloc-sg','[]','accept','accept','now','now')`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = quotaConcurrencyRoot(10) })
	if err != nil {
		t.Fatal(err)
	}
	f.handler = handler
	return f
}

func adminAllocation(id int64, adopt bool, ip string) quotaConcurrencyRequest {
	req := quotaConcurrencyRequest{username: "admin", path: fmt.Sprintf("/api/admin/vms/%d", id), method: "PATCH", payload: map[string]any{"ip": ip}}
	if adopt {
		req.method = "POST"
		req.path += "/adopt"
		req.payload = map[string]any{"owner_username": "carol", "vmname": fmt.Sprintf("carol-adopt-%d", id), "ip": ip, "cpu_key": "small", "cpu_cores": 1, "memory_gb": 2, "storage_key": "local", "disk_gb": 20, "bridge_key": "vmbr0", "boot_order": "order=scsi0;ide0", "security_group_name": "alloc-sg", "quota_exempt": true, "power": "stopped"}
	}
	return req
}

func TestCompetingVMAddresses(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second bool
	}{{"patch", false, false}, {"adopt", true, true}, {"mixed", true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			f := allocationFixture(t)
			a, b := f.ids[contractAliceAlpha], f.ids[contractBobSharedAlice]
			if tc.first {
				a = f.ids[contractAliceUnmanaged]
			}
			if tc.second {
				b = f.ids[contractBobUnmanaged]
			}
			results := runQuotaConcurrencyRequests(t, f, f.handler, []quotaConcurrencyRequest{adminAllocation(a, tc.first, "10.2.0.19/24"), adminAllocation(b, tc.second, "10.2.0.19/16")})
			requireOneQuotaConcurrencyStatus(t, results, 200, 409)
			if _, err := f.db.Exec("UPDATE vms SET ip='10.2.0.19/25' WHERE id IN ($1,$2)", a, b); !isUniqueConstraintError(err) {
				t.Fatalf("unique index: %v", err)
			}
		})
	}
}

func TestGroupRuleUpdateAndVMSaveDoNotDeadlock(t *testing.T) {
	f := allocationFixture(t)
	id := insertQuotaConcurrencyVM(t, f, "carol-lock-order", "carol", 202, false)
	if _, err := f.db.Exec(`UPDATE vms SET security_group_name='alloc-sg' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}

	gate, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if _, err := gate.Exec("SELECT id FROM security_groups WHERE name='alloc-sg' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}

	requests := []quotaConcurrencyRequest{
		{method: http.MethodPatch, path: "/api/security-groups/alloc-sg", username: "carol", payload: map[string]any{"policy_in": "accept", "policy_out": "accept", "rules": []any{}}},
		{method: http.MethodPatch, path: fmt.Sprintf("/api/vms/%d", id), username: "carol", payload: map[string]any{"security_group_name": "alloc-sg"}},
	}
	responses := make([]chan quotaConcurrencyResponse, len(requests))
	for i, req := range requests {
		responses[i] = make(chan quotaConcurrencyResponse, 1)
		go func() { responses[i] <- runQuotaConcurrencyRequests(t, f, f.handler, []quotaConcurrencyRequest{req})[0] }()
		deadline := time.Now().Add(4 * time.Second)
		for {
			var waiters int
			if err := f.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND pid<>pg_backend_pid()`).Scan(&waiters); err != nil {
				t.Fatal(err)
			}
			if waiters >= i+1 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("lock waiters = %d, want at least %d", waiters, i+1)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if err := gate.Rollback(); err != nil {
		t.Fatal(err)
	}
	for _, response := range responses {
		result := <-response
		if result.code != http.StatusOK {
			t.Fatalf("concurrent rule and VM update returned %d: %s", result.code, result.body)
		}
	}
	var version int
	if err := f.db.QueryRow(`SELECT version FROM vms WHERE id=$1`, id).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 3 {
		t.Fatalf("VM version = %d, want both updates serialized", version)
	}
}

func TestGroupDeletionAndBinding(t *testing.T) {
	for _, operation := range []string{"adopt", "create", "edit"} {
		for _, deleteFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/deleteFirst=%t", operation, deleteFirst), func(t *testing.T) {
				f := allocationFixture(t)
				// Block both HTTP transactions at the group row, then release in queue order.
				gate, err := f.db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer gate.Rollback()
				if _, err := gate.Exec("SELECT id FROM security_groups WHERE name='alloc-sg' FOR UPDATE"); err != nil {
					t.Fatal(err)
				}
				bind := adminAllocation(f.ids[contractAliceUnmanaged], true, "10.2.0.32/24")
				switch operation {
				case "create":
					if _, err := f.db.Exec(`UPDATE users SET groups_json='["limited"]' WHERE username='carol';INSERT INTO templates(cluster_key,template_vmid,name,real_status_json,last_seen_at,created_at,updated_at) VALUES('alpha',900,'base','{"target_node":"pve1"}','now','now','now')`); err != nil {
						t.Fatal(err)
					}
					bind = quotaConcurrencyRequest{method: "POST", path: "/api/vms", username: "carol", payload: map[string]any{"cluster_key": "alpha", "vmname": "carol-create", "cpu_key": "small", "cpu_cores": 1, "memory_gb": 2, "storage_key": "local", "disk_gb": 20, "bridge_key": "vmbr0", "template_vmid": 900, "security_group_name": "alloc-sg", "power": "stopped"}}
				case "edit":
					id := insertQuotaConcurrencyVM(t, f, "carol-edit", "carol", 201, false)
					bind = quotaConcurrencyRequest{method: "PATCH", path: fmt.Sprintf("/api/vms/%d", id), username: "carol", payload: map[string]any{"security_group_name": "alloc-sg"}}
				}
				del := quotaConcurrencyRequest{method: http.MethodDelete, path: "/api/security-groups/alloc-sg", username: "carol"}
				if deleteFirst {
					bind, del = del, bind
				}
				results := make([]chan quotaConcurrencyResponse, 2)
				for i, req := range []quotaConcurrencyRequest{bind, del} {
					results[i] = make(chan quotaConcurrencyResponse, 1)
					go func() { results[i] <- runQuotaConcurrencyRequests(t, f, f.handler, []quotaConcurrencyRequest{req})[0] }()
					deadline := time.Now().Add(4 * time.Second)
					for {
						var n int
						if err := f.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FROM security_groups%'`).Scan(&n); err != nil {
							t.Fatal(err)
						}
						if n == i+1 {
							break
						}
						if time.Now().After(deadline) {
							t.Fatalf("group lock waiters = %d, want %d", n, i+1)
						}
						time.Sleep(10 * time.Millisecond)
					}
				}
				if err := gate.Rollback(); err != nil {
					t.Fatal(err)
				}
				first, second := <-results[0], <-results[1]
				if (first.code != 200 && first.code != 201) || second.code != 400 {
					t.Fatalf("first=%+v second=%+v", first, second)
				}
				var dangling bool
				if err := f.db.QueryRow(`SELECT EXISTS(SELECT FROM vms v WHERE v.security_group_name='alloc-sg' AND NOT EXISTS(SELECT FROM security_groups g WHERE g.name=v.security_group_name AND g.owner_username=v.owner_username))`).Scan(&dangling); err != nil || dangling {
					t.Fatal("dangling binding", err)
				}
			})
		}
	}
}
