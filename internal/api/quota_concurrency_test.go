package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/NetUnion/pve-manage/internal/config"
)

type quotaConcurrencyRequest struct {
	method   string
	path     string
	username string
	payload  any
}

type quotaConcurrencyResponse struct {
	code int
	body string
}

func runQuotaConcurrencyRequests(t *testing.T, f *contractFixture, handler http.Handler, requests []quotaConcurrencyRequest) []quotaConcurrencyResponse {
	t.Helper()
	responses := make([]quotaConcurrencyResponse, len(requests))
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(len(requests))
	for i, request := range requests {
		body, err := json.Marshal(request.payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(request.method, request.path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if request.username != "" {
			req.AddCookie(f.cookie(request.username))
		}
		go func() {
			defer wg.Done()
			<-start
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)
			responses[i] = quotaConcurrencyResponse{code: recorder.Code, body: recorder.Body.String()}
		}()
	}
	close(start)
	wg.Wait()
	return responses
}

func requireOneQuotaConcurrencyStatus(t *testing.T, responses []quotaConcurrencyResponse, success, failure int) {
	t.Helper()
	succeeded := 0
	for _, response := range responses {
		switch response.code {
		case success:
			succeeded++
		case failure:
		default:
			t.Fatalf("unexpected response status %d (want one %d and the rest %d): %s", response.code, success, failure, response.body)
		}
	}
	if succeeded != 1 {
		t.Fatalf("successful responses = %d, want 1; responses = %+v", succeeded, responses)
	}
}

func insertQuotaConcurrencyVM(t *testing.T, f *contractFixture, label, owner string, vmid int, quotaExempt bool) int64 {
	t.Helper()
	seed := f.seeds[contractAliceEmpty]
	seed.OwnerUsername = owner
	seed.VMID = vmid
	seed.VMName = label
	seed.IP = fmt.Sprintf("10.0.1.%d", vmid)
	seed.Node = "pve1"
	seed.TargetNode = "pve1"
	seed.Password = "initial-password"
	seed.SSHKeys = []string{}
	seed.SharedUsernames = []string{}
	seed.SecurityGroupName = owner + "-sg"
	seed.UESTCRestricted = false
	seed.QuotaExempt = quotaExempt
	seed.Managed = true
	seed.TaskQueuePaused = false
	seed.Config = `{"cpu_key":"small","cpu_cores":1,"memory_gb":1,"storage_key":"local","disk_gb":20,"bridge_key":"vmbr0","boot_order":"scsi0"}`
	seed.PreferStatus = `{"generation":1,"power":"stopped","cpu_cores":1,"memory_gb":1,"disk_gb":20}`
	seed.RealStatus = `{"status":"stopped"}`
	seed.SyncState = "synced"
	seed.SyncError = nil
	seed.Version = 1
	seed.DeletedAt = nil
	seed.Metrics = nil
	if err := f.insertVM(label, seed); err != nil {
		t.Fatal(err)
	}
	return f.ids[label]
}

func quotaConcurrencyRoot(securityGroups int) config.Root {
	root := contractLimitedRoot()
	limit := root.User.Limit["limited"]
	limit.Number = 10
	limit.CPU = 10
	limit.Memory = 20
	limit.Storage = 200
	limit.SecurityGroup = securityGroups
	root.User.Limit["limited"] = limit
	return root
}

func TestHandlerConcurrentCreateVMEnforcesOwnerQuota(t *testing.T) {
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
	if _, err := f.db.ExecContext(t.Context(), `
		INSERT INTO templates(cluster_key, template_vmid, name, description, os_type, real_status_json, last_seen_at, created_at, updated_at)
		VALUES('alpha', 900, 'base', NULL, NULL, '{"target_node":"pve1"}', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z')
	`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = contractLimitedRoot() })
	if err != nil {
		t.Fatal(err)
	}

	requests := make([]quotaConcurrencyRequest, 2)
	for i := range requests {
		requests[i] = quotaConcurrencyRequest{
			method: http.MethodPost, path: "/api/vms", username: "carol",
			payload: map[string]any{
				"cluster_key": "alpha", "vmname": fmt.Sprintf("carol-create-%d", i),
				"cpu_key": "small", "cpu_cores": 1, "memory_gb": 2,
				"storage_key": "local", "disk_gb": 20, "bridge_key": "vmbr0",
				"template_vmid": 900, "security_group_name": "carol-sg", "power": "stopped",
			},
		}
	}
	responses := runQuotaConcurrencyRequests(t, f, handler, requests)
	requireOneQuotaConcurrencyStatus(t, responses, http.StatusCreated, http.StatusBadRequest)

	var vmCount, taskCount int
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vms WHERE owner_username = 'carol' AND managed = 1 AND quota_exempt = 0`).Scan(&vmCount); err != nil {
		t.Fatal(err)
	}
	if vmCount != 1 {
		t.Fatalf("counted VMs = %d, want 1", vmCount)
	}
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vm_tasks vt JOIN vms v ON v.id = vt.vm_id WHERE v.owner_username = 'carol'`).Scan(&taskCount); err != nil {
		t.Fatal(err)
	}
	if taskCount != 1 {
		t.Fatalf("tasks = %d, want 1", taskCount)
	}
}

func TestHandlerConcurrentAdoptVMEnforcesOwnerQuota(t *testing.T) {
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
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = contractLimitedRoot() })
	if err != nil {
		t.Fatal(err)
	}

	ids := []int64{f.ids[contractAliceUnmanaged], f.ids[contractBobUnmanaged]}
	requests := make([]quotaConcurrencyRequest, len(ids))
	for i, id := range ids {
		requests[i] = quotaConcurrencyRequest{
			method: http.MethodPost, path: fmt.Sprintf("/api/admin/vms/%d/adopt", id), username: "admin",
			payload: map[string]any{
				"owner_username": "carol", "vmname": fmt.Sprintf("carol-adopt-%d", i), "ip": fmt.Sprintf("10.0.2.%d/24", 10+i),
				"cpu_key": "small", "cpu_cores": 1, "memory_gb": 2,
				"storage_key": "local", "disk_gb": 20, "bridge_key": "vmbr0", "boot_order": "order=scsi0;ide0",
				"ssh_key_ids": []int{}, "shared_usernames": []string{}, "security_group_name": "carol-sg",
				"quota_exempt": false, "power": "stopped",
			},
		}
	}
	responses := runQuotaConcurrencyRequests(t, f, handler, requests)
	requireOneQuotaConcurrencyStatus(t, responses, http.StatusOK, http.StatusBadRequest)

	var managedCount, taskCount int
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vms WHERE owner_username = 'carol' AND managed = 1`).Scan(&managedCount); err != nil {
		t.Fatal(err)
	}
	if managedCount != 1 {
		t.Fatalf("adopted VMs = %d, want 1", managedCount)
	}
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vm_tasks vt JOIN vms v ON v.id = vt.vm_id WHERE v.owner_username = 'carol' AND vt.kind = 'apply'`).Scan(&taskCount); err != nil {
		t.Fatal(err)
	}
	if taskCount != 1 {
		t.Fatalf("adopt tasks = %d, want 1", taskCount)
	}
}

func TestHandlerConcurrentDisableQuotaExemptEnforcesOwnerQuota(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `UPDATE users SET groups_json = '["limited"]' WHERE username = 'carol'`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = contractLimitedRoot() })
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{
		insertQuotaConcurrencyVM(t, f, "carol-exempt-a", "carol", 501, true),
		insertQuotaConcurrencyVM(t, f, "carol-exempt-b", "carol", 502, true),
	}

	forbidden := runQuotaConcurrencyRequests(t, f, handler, []quotaConcurrencyRequest{{
		method: http.MethodPatch, path: fmt.Sprintf("/api/admin/vms/%d/quota-exempt", ids[0]), username: "carol",
		payload: map[string]any{"quota_exempt": false},
	}})
	contractRequireStatusCode(t, forbidden[0].code, http.StatusForbidden, forbidden[0].body)

	requests := make([]quotaConcurrencyRequest, len(ids))
	for i, id := range ids {
		requests[i] = quotaConcurrencyRequest{
			method: http.MethodPatch, path: fmt.Sprintf("/api/admin/vms/%d/quota-exempt", id), username: "admin",
			payload: map[string]any{"quota_exempt": false},
		}
	}
	responses := runQuotaConcurrencyRequests(t, f, handler, requests)
	requireOneQuotaConcurrencyStatus(t, responses, http.StatusOK, http.StatusBadRequest)

	var counted, exempt, tasks int
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vms WHERE owner_username = 'carol' AND managed = 1 AND quota_exempt = 0`).Scan(&counted); err != nil {
		t.Fatal(err)
	}
	if counted != 1 {
		t.Fatalf("newly counted VMs = %d, want 1", counted)
	}
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vms WHERE owner_username = 'carol' AND managed = 1 AND quota_exempt = 1`).Scan(&exempt); err != nil {
		t.Fatal(err)
	}
	if exempt != 1 {
		t.Fatalf("still exempt VMs = %d, want 1", exempt)
	}
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM vm_tasks vt JOIN vms v ON v.id = vt.vm_id WHERE v.owner_username = 'carol'`).Scan(&tasks); err != nil {
		t.Fatal(err)
	}
	if tasks != 1 {
		t.Fatalf("disable tasks = %d, want 1", tasks)
	}
}

func TestHandlerRepeatedQuotaExemptRequestsAreIdempotent(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `UPDATE users SET groups_json = '["limited"]' WHERE username = 'carol'`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = quotaConcurrencyRoot(2) })
	if err != nil {
		t.Fatal(err)
	}
	id := insertQuotaConcurrencyVM(t, f, "carol-idempotent", "carol", 504, false)
	requests := make([]quotaConcurrencyRequest, 8)
	for i := range requests {
		requests[i] = quotaConcurrencyRequest{
			method: http.MethodPatch, path: fmt.Sprintf("/api/admin/vms/%d/quota-exempt", id), username: "admin",
			payload: map[string]any{"quota_exempt": true},
		}
	}
	responses := runQuotaConcurrencyRequests(t, f, handler, requests)
	for _, response := range responses {
		if response.code != http.StatusOK {
			t.Fatalf("idempotent update status = %d, want 200: %s", response.code, response.body)
		}
	}

	var quotaExempt, version, taskCount, firstSeq, laterSeqs int
	if err := f.db.QueryRowContext(t.Context(), `SELECT quota_exempt, version FROM vms WHERE id = $1`, id).Scan(&quotaExempt, &version); err != nil {
		t.Fatal(err)
	}
	if quotaExempt != 1 || version != 2 {
		t.Fatalf("persisted exempt/version = %d/%d, want 1/2", quotaExempt, version)
	}
	if err := f.db.QueryRowContext(t.Context(), `
		SELECT COUNT(*), COALESCE(MIN(seq), 0), COALESCE(MAX(seq) - MIN(seq), 0)
		FROM vm_tasks WHERE vm_id = $1
	`, id).Scan(&taskCount, &firstSeq, &laterSeqs); err != nil {
		t.Fatal(err)
	}
	if taskCount != 1 || firstSeq != 1 || laterSeqs != 0 {
		t.Fatalf("duplicate requests produced tasks count/min/range = %d/%d/%d, want 1/1/0", taskCount, firstSeq, laterSeqs)
	}
}

func TestHandlerConcurrentVMUpdatesPreserveFieldsAndTaskSequence(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `UPDATE users SET groups_json = '["limited"]' WHERE username = 'carol'`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = quotaConcurrencyRoot(2) })
	if err != nil {
		t.Fatal(err)
	}
	id := insertQuotaConcurrencyVM(t, f, "carol-concurrent", "carol", 503, false)
	path := fmt.Sprintf("/api/vms/%d", id)
	requests := []quotaConcurrencyRequest{
		{method: http.MethodPatch, path: path, username: "admin", payload: map[string]any{"vmname": "carol-renamed"}},
		{method: http.MethodPatch, path: path, username: "admin", payload: map[string]any{"shared_usernames": []string{"alice"}}},
		{method: http.MethodPatch, path: path, username: "admin", payload: map[string]any{"uestc_restricted": true}},
		{method: http.MethodPatch, path: path, username: "admin", payload: map[string]any{"password": "updated-password"}},
		{method: http.MethodPatch, path: fmt.Sprintf("/api/admin/vms/%d/quota-exempt", id), username: "admin", payload: map[string]any{"quota_exempt": true}},
	}
	responses := runQuotaConcurrencyRequests(t, f, handler, requests)
	for _, response := range responses {
		if response.code != http.StatusOK {
			t.Fatalf("update status = %d, want 200: %s", response.code, response.body)
		}
	}

	var vmName, password, sharedRaw, configRaw, preferRaw string
	var uestcRestricted, quotaExempt, version, taskCount int
	if err := f.db.QueryRowContext(t.Context(), `
		SELECT vmname, password, shared_usernames_json, uestc_restricted, quota_exempt, version, config_json, prefer_status_json
		FROM vms WHERE id = $1
	`, id).Scan(&vmName, &password, &sharedRaw, &uestcRestricted, &quotaExempt, &version, &configRaw, &preferRaw); err != nil {
		t.Fatal(err)
	}
	if vmName != "carol-renamed" || password != "updated-password" || sharedRaw != `["alice"]` || uestcRestricted != 1 || quotaExempt != 1 {
		t.Fatalf("concurrent update lost fields: name=%q password=%q shared=%s uestc=%d exempt=%d", vmName, password, sharedRaw, uestcRestricted, quotaExempt)
	}
	if version != 6 {
		t.Fatalf("version = %d, want 6", version)
	}
	for name, raw := range map[string]string{"config": configRaw, "prefer_status": preferRaw} {
		var snapshot struct {
			QuotaExempt     bool     `json:"quota_exempt"`
			SharedUsernames []string `json:"shared_usernames"`
			UESTCRestricted bool     `json:"uestc_restricted"`
			PasswordSynced  *bool    `json:"password_synced"`
		}
		if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
			t.Fatal(err)
		}
		if !snapshot.QuotaExempt || len(snapshot.SharedUsernames) != 1 || snapshot.SharedUsernames[0] != "alice" || !snapshot.UESTCRestricted || (name == "config" && (snapshot.PasswordSynced == nil || *snapshot.PasswordSynced)) {
			t.Fatalf("%s snapshot lost concurrent fields: %s", name, raw)
		}
	}

	rows, err := f.db.QueryContext(t.Context(), `SELECT seq FROM vm_tasks WHERE vm_id = $1 ORDER BY seq`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var seqs []int
	for rows.Next() {
		var seq int
		if err := rows.Scan(&seq); err != nil {
			t.Fatal(err)
		}
		seqs = append(seqs, seq)
		taskCount++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if taskCount != len(requests) {
		t.Fatalf("task count = %d, want %d", taskCount, len(requests))
	}
	for i, seq := range seqs {
		if seq != i+1 {
			t.Fatalf("task seqs = %v, want contiguous sequence", seqs)
		}
	}
}

func TestHandlerConcurrentSecurityGroupCreationLimitAndConflict(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.db.ExecContext(t.Context(), `UPDATE users SET groups_json = '["limited"]' WHERE username IN ('carol', 'bob')`); err != nil {
		t.Fatal(err)
	}
	handler, err := newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = quotaConcurrencyRoot(1) })
	if err != nil {
		t.Fatal(err)
	}
	requests := make([]quotaConcurrencyRequest, 6)
	for i := range requests {
		requests[i] = quotaConcurrencyRequest{
			method: http.MethodPost, path: "/api/security-groups", username: "carol",
			payload: map[string]any{"name": fmt.Sprintf("carol-sg-%d", i)},
		}
	}
	responses := runQuotaConcurrencyRequests(t, f, handler, requests)
	requireOneQuotaConcurrencyStatus(t, responses, http.StatusCreated, http.StatusBadRequest)
	var carolGroups int
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM security_groups WHERE owner_username = 'carol'`).Scan(&carolGroups); err != nil {
		t.Fatal(err)
	}
	if carolGroups != 1 {
		t.Fatalf("carol security groups = %d, want 1", carolGroups)
	}

	handler, err = newContractHandlerWithConfig(t, f.db, func(cfg *config.App) { cfg.Root = quotaConcurrencyRoot(3) })
	if err != nil {
		t.Fatal(err)
	}
	for i := range requests {
		requests[i] = quotaConcurrencyRequest{
			method: http.MethodPost, path: "/api/security-groups", username: "bob",
			payload: map[string]any{"name": "duplicate-sg"},
		}
	}
	responses = runQuotaConcurrencyRequests(t, f, handler, requests)
	requireOneQuotaConcurrencyStatus(t, responses, http.StatusCreated, http.StatusConflict)
	var bobGroups int
	if err := f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM security_groups WHERE owner_username = 'bob' AND name = 'duplicate-sg'`).Scan(&bobGroups); err != nil {
		t.Fatal(err)
	}
	if bobGroups != 1 {
		t.Fatalf("duplicate security groups = %d, want 1", bobGroups)
	}
}

func contractRequireStatusCode(t *testing.T, got, want int, body string) {
	t.Helper()
	if got != want {
		t.Fatalf("status = %d, want %d; body = %s", got, want, body)
	}
}
