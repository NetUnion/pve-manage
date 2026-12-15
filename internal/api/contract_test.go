package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
)

const (
	contractAliceAlpha      = "alice-alpha"
	contractAliceBeta       = "alice-beta"
	contractAliceEmpty      = "alice-empty-metrics"
	contractAliceDeleted    = "alice-deleted"
	contractAliceUnmanaged  = "alice-unmanaged"
	contractBobSharedAlice  = "bob-shared-alice"
	contractBobSharedSubstr = "bob-shared-alice2"
	contractBobUnmanaged    = "bob-shared-unmanaged"
	contractBobPrivate      = "bob-private"
	contractBobDeleted      = "bob-deleted"
	contractAdminOwn        = "admin-own"

	contractWindowSeconds = 30 * 24 * 60 * 60
	contractCookieName    = "pve_contract_session"
	contractSessionSecret = "isolated-test-only-signing-secret-123456"
	contractClientSecret  = "contract-test-secret"
	contractAlicePassword = "alice-secret-password"
)

type contractMetricPoint struct {
	Time      string  `json:"time"`
	CPU       float64 `json:"cpu"`
	Memory    float64 `json:"memory"`
	DiskRead  float64 `json:"disk_read,omitempty"`
	DiskWrite float64 `json:"disk_write,omitempty"`
	DiskIO    float64 `json:"disk_io"`
	Network   float64 `json:"network"`
}

type contractMetrics struct {
	WindowSeconds int     `json:"window_seconds"`
	Samples       int     `json:"samples"`
	CPU           float64 `json:"cpu"`
	Memory        float64 `json:"memory"`
	DiskIO        float64 `json:"disk_io"`
	Network       float64 `json:"network"`
}

type contractVM struct {
	ID                 int64                  `json:"id"`
	OwnerUsername      string                 `json:"owner_username"`
	ClusterKey         string                 `json:"cluster_key"`
	VMID               int                    `json:"vmid"`
	VMName             string                 `json:"vmname"`
	IP                 string                 `json:"ip"`
	Node               string                 `json:"node"`
	TargetNode         string                 `json:"target_node"`
	Password           string                 `json:"password"`
	SSHKeys            []string               `json:"sshkeys"`
	SharedUsernames    []string               `json:"shared_usernames"`
	SecurityGroupName  string                 `json:"security_group_name"`
	UESTCRestricted    bool                   `json:"uestc_restricted"`
	QuotaExempt        bool                   `json:"quota_exempt"`
	Managed            bool                   `json:"managed"`
	TaskQueuePaused    bool                   `json:"task_queue_paused"`
	Config             json.RawMessage        `json:"config"`
	PreferStatus       json.RawMessage        `json:"prefer_status"`
	RealStatus         json.RawMessage        `json:"real_status"`
	SyncState          string                 `json:"sync_state"`
	SyncError          *string                `json:"sync_error,omitempty"`
	Version            int                    `json:"version"`
	CreatedAt          string                 `json:"created_at"`
	UpdatedAt          string                 `json:"updated_at"`
	DeletedAt          *string                `json:"deleted_at,omitempty"`
	DeleteRequestedAt  *string                `json:"delete_requested_at,omitempty"`
	DeleteExecuteAfter *string                `json:"delete_execute_after,omitempty"`
	Metrics            *contractMetrics       `json:"metrics,omitempty"`
	MetricsHistory     []contractMetricPoint  `json:"metrics_history,omitempty"`
	Tasks              []contractVMDetailTask `json:"tasks"`
}

type contractVMDetailTask struct {
	ID           int64           `json:"id"`
	VMID         int64           `json:"vm_id"`
	Seq          int             `json:"seq"`
	Kind         string          `json:"kind"`
	Payload      json.RawMessage `json:"payload"`
	Status       string          `json:"status"`
	AttemptCount int             `json:"attempt_count"`
}

type contractVMSeed struct {
	OwnerUsername     string
	ClusterKey        string
	VMID              int
	VMName            string
	IP                string
	Node              string
	TargetNode        string
	Password          string
	SSHKeys           []string
	SharedUsernames   []string
	SecurityGroupName string
	UESTCRestricted   bool
	QuotaExempt       bool
	Managed           bool
	TaskQueuePaused   bool
	Config            string
	PreferStatus      string
	RealStatus        string
	SyncState         string
	SyncError         *string
	Version           int
	CreatedAt         string
	UpdatedAt         string
	DeletedAt         *string
	Metrics           []contractMetricPoint
}

type contractFixture struct {
	t       *testing.T
	db      *sql.DB
	handler http.Handler
	ids     map[string]int64
	byID    map[int64]string
	seeds   map[string]contractVMSeed
	points  map[string][]contractMetricPoint
}

func newContractFixture(t *testing.T) *contractFixture {
	t.Helper()
	database := performanceDatabase(t)

	for _, user := range []struct {
		name  string
		admin bool
	}{
		{name: "alice"},
		{name: "bob"},
		{name: "carol"},
		{name: "admin", admin: true},
	} {
		isAdmin := 0
		if user.admin {
			isAdmin = 1
		}
		if _, err := database.ExecContext(t.Context(), `
			INSERT INTO users(username, email, name, groups_json, is_active, is_admin, created_at, updated_at)
			VALUES($1, $2, $3, '[]', 1, $4, $5, $5)
		`, user.name, user.name+"@example.test", user.name, isAdmin, "2026-10-01T00:00:00Z"); err != nil {
			t.Fatalf("seed user %s: %v", user.name, err)
		}
	}

	handler, err := newContractHandler(t, database)
	if err != nil {
		t.Fatal(err)
	}

	f := &contractFixture{
		t:       t,
		db:      database,
		handler: handler,
		ids:     make(map[string]int64),
		byID:    make(map[int64]string),
		seeds:   make(map[string]contractVMSeed),
		points:  make(map[string][]contractMetricPoint),
	}

	baseTime := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	pointsAliceAlpha := []contractMetricPoint{
		{Time: baseTime.Format(time.RFC3339), CPU: 0.10, Memory: 0.25, DiskRead: 1.0, DiskWrite: 2.0, DiskIO: 3.5, Network: 10},
		{Time: baseTime.Add(time.Hour).Format(time.RFC3339), CPU: 0.20, Memory: 0.50, DiskRead: 3.0, DiskWrite: 4.0, DiskIO: 7.5, Network: 20},
		{Time: baseTime.Add(2 * time.Hour).Format(time.RFC3339), CPU: 0.90, Memory: 1.00, DiskRead: 5.0, DiskWrite: 6.0, DiskIO: 11.5, Network: 60},
	}
	pointsAliceBeta := []contractMetricPoint{
		{Time: baseTime.Add(24 * time.Hour).Format(time.RFC3339), CPU: 0.50, Memory: 1.0, DiskRead: 0.5, DiskWrite: 0.75, DiskIO: 2.0, Network: 5},
		{Time: baseTime.Add(25 * time.Hour).Format(time.RFC3339), CPU: 0.70, Memory: 3.0, DiskRead: 1.5, DiskWrite: 2.25, DiskIO: 4.0, Network: 15},
	}
	pointsAdminOwn := []contractMetricPoint{
		{Time: baseTime.Add(3 * time.Hour).Format(time.RFC3339), CPU: 0.12, Memory: 0.34, DiskRead: 0.1, DiskWrite: 0.2, DiskIO: 0.56, Network: 0.78},
	}
	pointsBobSharedAlice := []contractMetricPoint{
		{Time: baseTime.Add(4 * time.Hour).Format(time.RFC3339), CPU: 0.33, Memory: 0.66, DiskRead: 0.3, DiskWrite: 0.4, DiskIO: 1.23, Network: 4.56},
		{Time: baseTime.Add(5 * time.Hour).Format(time.RFC3339), CPU: 0.44, Memory: 0.55, DiskRead: 0.5, DiskWrite: 0.6, DiskIO: 2.34, Network: 5.67},
	}
	pointsBobPrivate := []contractMetricPoint{
		{Time: baseTime.Add(6 * time.Hour).Format(time.RFC3339), CPU: 0.10, Memory: 1.0, DiskRead: 0.1, DiskWrite: 0.2, DiskIO: 10, Network: 1},
		{Time: baseTime.Add(7 * time.Hour).Format(time.RFC3339), CPU: 0.20, Memory: 2.0, DiskRead: 0.2, DiskWrite: 0.3, DiskIO: 20, Network: 3},
		{Time: baseTime.Add(8 * time.Hour).Format(time.RFC3339), CPU: 0.30, Memory: 3.0, DiskRead: 0.3, DiskWrite: 0.4, DiskIO: 30, Network: 5},
		{Time: baseTime.Add(9 * time.Hour).Format(time.RFC3339), CPU: 0.40, Memory: 4.0, DiskRead: 0.4, DiskWrite: 0.5, DiskIO: 40, Network: 7},
	}

	baseSeed := contractVMSeed{
		IP:                "10.0.0.1",
		Node:              "pve1",
		TargetNode:        "pve1",
		Password:          "vm-secret-password",
		SSHKeys:           []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5 default@host"},
		SharedUsernames:   []string{},
		SecurityGroupName: "default-sg",
		Config:            `{"cpu_cores":2,"memory_gb":4,"disk_gb":20,"storage_key":"local-lvm","bridge_key":"vmbr0","boot_order":"scsi0"}`,
		PreferStatus:      `{"power":"stopped","generation":1}`,
		RealStatus:        `{"node":"pve1","status":"stopped"}`,
		SyncState:         "synced",
		Version:           1,
		CreatedAt:         "2026-10-15T00:00:00Z",
		UpdatedAt:         "2026-10-15T00:05:00Z",
		Managed:           true,
	}

	seed := func(mutate func(*contractVMSeed)) contractVMSeed {
		value := baseSeed
		value.SSHKeys = append([]string(nil), baseSeed.SSHKeys...)
		value.SharedUsernames = append([]string(nil), baseSeed.SharedUsernames...)
		mutate(&value)
		return value
	}

	entries := []struct {
		label string
		seed  contractVMSeed
	}{
		{
			label: contractAdminOwn,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "admin"
				s.ClusterKey = "alpha"
				s.VMID = 80
				s.VMName = contractAdminOwn
				s.IP = "10.0.0.80"
				s.Password = "admin-secret-password"
				s.SSHKeys = []string{"ssh-ed25519 AAAAadmin admin@host"}
				s.SecurityGroupName = "admin-sg"
				s.Config = `{"cpu_cores":1,"memory_gb":1,"disk_gb":20,"storage_key":"local","bridge_key":"vmbr1","boot_order":"scsi0"}`
				s.PreferStatus = `{"power":"running","generation":3}`
				s.RealStatus = `{"node":"pve3","status":"running"}`
				s.SyncState = "syncing"
				s.SyncError = contractStringPtr("sync warning")
				s.Version = 4
				s.UpdatedAt = "2026-10-16T00:00:00Z"
				s.Metrics = pointsAdminOwn
			}),
		},
		{
			label: contractBobSharedAlice,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "bob"
				s.ClusterKey = "alpha"
				s.VMID = 100
				s.VMName = contractBobSharedAlice
				s.IP = "10.0.0.100"
				s.Password = "shared-secret-password"
				s.SharedUsernames = []string{"alice"}
				s.Metrics = pointsBobSharedAlice
			}),
		},
		{
			label: contractBobUnmanaged,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "bob"
				s.ClusterKey = "alpha"
				s.VMID = 120
				s.VMName = contractBobUnmanaged
				s.IP = "10.0.0.120"
				s.SharedUsernames = []string{"alice"}
				s.Managed = false
			}),
		},
		{
			label: contractBobSharedSubstr,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "bob"
				s.ClusterKey = "alpha"
				s.VMID = 150
				s.VMName = contractBobSharedSubstr
				s.IP = "10.0.0.150"
				s.SharedUsernames = []string{"alice2"}
			}),
		},
		{
			label: contractAliceEmpty,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "alice"
				s.ClusterKey = "alpha"
				s.VMID = 250
				s.VMName = contractAliceEmpty
				s.IP = "10.0.0.250"
				s.SharedUsernames = []string{"carol"}
			}),
		},
		{
			label: contractAliceAlpha,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "alice"
				s.ClusterKey = "alpha"
				s.VMID = 300
				s.VMName = "alice-lab-vm"
				s.IP = "10.0.0.30"
				s.Node = "pve1"
				s.TargetNode = "pve2"
				s.Password = contractAlicePassword
				s.SSHKeys = []string{"ssh-rsa AAAAB3NzaC1yc2EAAA alice@laptop", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5 backup@host"}
				s.SharedUsernames = []string{"carol"}
				s.SecurityGroupName = "alice-sg"
				s.UESTCRestricted = true
				s.QuotaExempt = true
				s.TaskQueuePaused = true
				s.Config = `{"cpu_cores":4,"memory_gb":8,"disk_gb":40,"storage_key":"ceph-pool","bridge_key":"vmbr0","boot_order":"scsi0"}`
				s.PreferStatus = `{"power":"running","generation":2}`
				s.RealStatus = `{"node":"pve1","status":"running","uptime":12345}`
				s.SyncState = "pending"
				s.SyncError = contractStringPtr("waiting for worker")
				s.Version = 7
				s.CreatedAt = "2026-11-01T00:00:00Z"
				s.UpdatedAt = "2026-11-01T02:30:00Z"
				s.Metrics = pointsAliceAlpha
			}),
		},
		{
			label: contractAliceUnmanaged,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "alice"
				s.ClusterKey = "alpha"
				s.VMID = 350
				s.VMName = contractAliceUnmanaged
				s.IP = "10.0.0.350"
				s.Managed = false
			}),
		},
		{
			label: contractBobPrivate,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "bob"
				s.ClusterKey = "beta"
				s.VMID = 150
				s.VMName = contractBobPrivate
				s.IP = "10.0.1.50"
				s.Password = "private-secret-password"
				s.Metrics = pointsBobPrivate
			}),
		},
		{
			label: contractAliceBeta,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "alice"
				s.ClusterKey = "beta"
				s.VMID = 200
				s.VMName = contractAliceBeta
				s.IP = "10.0.1.200"
				s.SharedUsernames = nil
				s.Metrics = pointsAliceBeta
			}),
		},
		{
			label: contractAliceDeleted,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "alice"
				s.ClusterKey = "alpha"
				s.VMID = 50
				s.VMName = contractAliceDeleted
				s.IP = "10.0.0.50"
				s.DeletedAt = contractStringPtr("2026-10-01T00:00:00Z")
			}),
		},
		{
			label: contractBobDeleted,
			seed: seed(func(s *contractVMSeed) {
				s.OwnerUsername = "bob"
				s.ClusterKey = "beta"
				s.VMID = 90
				s.VMName = contractBobDeleted
				s.IP = "10.0.1.90"
				s.SharedUsernames = []string{"alice"}
				s.DeletedAt = contractStringPtr("2026-10-02T00:00:00Z")
			}),
		},
	}

	for _, entry := range entries {
		if err := f.insertVM(entry.label, entry.seed); err != nil {
			t.Fatalf("seed VM %s: %v", entry.label, err)
		}
	}

	// Detail responses must still include queued tasks for authorized callers.
	if _, err := database.ExecContext(t.Context(), `
		INSERT INTO vm_tasks(vm_id, seq, kind, payload_json, status, error, attempt_count, created_at, updated_at, started_at, finished_at)
		VALUES($1, 1, 'power', '{"power":"running"}', 'done', NULL, 2, $2, $2, $2, $2)
	`, f.ids[contractAliceAlpha], "2026-11-01T03:00:00Z"); err != nil {
		t.Fatalf("seed vm task: %v", err)
	}

	return f
}

func newContractHandler(t *testing.T, database *sql.DB) (http.Handler, error) {
	t.Helper()
	return newContractHandlerWithConfig(t, database, nil)
}

func newContractHandlerWithConfig(t *testing.T, database *sql.DB, customize func(*config.App)) (http.Handler, error) {
	t.Helper()
	var issuer string
	oidcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                issuer,
				"authorization_endpoint":                issuer + "/authorize",
				"token_endpoint":                        issuer + "/token",
				"jwks_uri":                              issuer + "/jwks",
				"response_types_supported":              []string{"code"},
				"subject_types_supported":               []string{"public"},
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/jwks":
			_, _ = w.Write([]byte(`{"keys":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(oidcServer.Close)
	issuer = oidcServer.URL

	cfg := &config.App{
		OIDC: config.OIDC{
			Issuer:       issuer,
			ClientID:     "contract-client",
			ClientSecret: contractClientSecret,
			RedirectURL:  "http://127.0.0.1/auth/callback",
			Claims: config.OIDCClaims{
				Username: "preferred_username",
				Groups:   "groups",
			},
			Session: config.SessionConfig{SessionSecret: contractSessionSecret,
				CookieName:     contractCookieName,
				CookieSameSite: "lax",
				MaxAgeSeconds:  3600,
			},
		},
		Tokens: config.TokenFile{
			Cluster: map[string]config.ClusterToken{
				"alpha": {Site: "https://pve.example.test/", Token: "cluster-token"},
				"beta":  {Site: "https://pve.example.test/", Token: "cluster-token"},
			},
		},
	}
	if customize != nil {
		customize(cfg)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server, err := NewServer(t.Context(), logger, cfg, database)
	if err != nil {
		return nil, err
	}
	return server.Handler(), nil
}

func (f *contractFixture) insertVM(label string, seed contractVMSeed) error {
	sshRaw, err := json.Marshal(seed.SSHKeys)
	if err != nil {
		return err
	}
	shared := seed.SharedUsernames
	if shared == nil {
		shared = []string{}
	}
	sharedRaw, err := json.Marshal(shared)
	if err != nil {
		return err
	}
	metricsRaw := "[]"
	if len(seed.Metrics) > 0 {
		data, err := json.Marshal(seed.Metrics)
		if err != nil {
			return err
		}
		metricsRaw = string(data)
	}
	var syncErr any
	if seed.SyncError != nil {
		syncErr = *seed.SyncError
	}
	var deletedAt any
	if seed.DeletedAt != nil {
		deletedAt = *seed.DeletedAt
	}
	var id int64
	err = f.db.QueryRowContext(f.t.Context(), `
		INSERT INTO vms (
			owner_username, cluster_key, vmid, vmname, ip, node, target_node, password,
			sshkeys_json, shared_usernames_json, security_group_name,
			uestc_restricted, quota_exempt, managed, task_queue_paused,
			config_json, prefer_status_json, real_status_json,
			sync_state, sync_error, version, created_at, updated_at,
			deleted_at, delete_requested_at, delete_execute_after, metrics_json
		) VALUES(
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11,
			$12, $13, $14, $15,
			$16, $17, $18,
			$19, $20, $21, $22, $23,
			$24, NULL, NULL, $25
		) RETURNING id
	`,
		seed.OwnerUsername, seed.ClusterKey, seed.VMID, seed.VMName, seed.IP, seed.Node, seed.TargetNode, seed.Password,
		string(sshRaw), string(sharedRaw), seed.SecurityGroupName,
		contractInt(seed.UESTCRestricted), contractInt(seed.QuotaExempt), contractInt(seed.Managed), contractInt(seed.TaskQueuePaused),
		seed.Config, seed.PreferStatus, seed.RealStatus,
		seed.SyncState, syncErr, seed.Version, seed.CreatedAt, seed.UpdatedAt,
		deletedAt, metricsRaw,
	).Scan(&id)
	if err != nil {
		return err
	}
	f.ids[label] = id
	f.byID[id] = label
	f.seeds[label] = seed
	f.points[label] = append([]contractMetricPoint(nil), seed.Metrics...)
	return nil
}

func contractInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (f *contractFixture) cookie(username string) *http.Cookie {
	payload, _ := json.Marshal(struct {
		Username string `json:"username"`
		Expires  int64  `json:"expires"`
	}{
		Username: username,
		Expires:  time.Now().Add(time.Hour).Unix(),
	})
	mac := hmac.New(sha256.New, []byte(contractSessionSecret))
	_, _ = mac.Write(payload)
	value := base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return &http.Cookie{Name: contractCookieName, Value: value}
}

func (f *contractFixture) request(method, path, username string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if username != "" {
		req.AddCookie(f.cookie(username))
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func contractRequireStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, want, rec.Body.String())
	}
}

func contractDecodeItems(t *testing.T, body []byte) []map[string]json.RawMessage {
	t.Helper()
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode envelope: %v; body=%s", err, string(body))
	}
	rawItems, ok := envelope["items"]
	if !ok {
		t.Fatalf("response missing items: %s", string(body))
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(rawItems, &items); err != nil {
		t.Fatalf("decode items: %v; body=%s", err, string(body))
	}
	return items
}

func contractAssertItemIDs(t *testing.T, items []map[string]json.RawMessage, want []int64) {
	t.Helper()
	got := make([]int64, 0, len(items))
	for _, item := range items {
		rawID, ok := item["id"]
		if !ok {
			t.Fatalf("item missing id: %v", item)
		}
		var id int64
		if err := json.Unmarshal(rawID, &id); err != nil {
			t.Fatalf("decode item id: %v", err)
		}
		got = append(got, id)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("item ids = %v, want %v", got, want)
	}
}

func contractAssertListOmissions(t *testing.T, item map[string]json.RawMessage) {
	t.Helper()
	if _, ok := item["password"]; ok {
		t.Fatalf("list item serialized password field: %s", item["password"])
	}
	if _, ok := item["metrics_history"]; ok {
		t.Fatalf("list item serialized metrics_history: %s", item["metrics_history"])
	}
	if _, ok := item["deleted_at"]; ok {
		t.Fatalf("active list item serialized deleted_at: %s", item["deleted_at"])
	}
}

func contractApproxEqual(got, want float64) bool {
	return math.Abs(got-want) <= 1e-9
}

func contractAssertMetricsSummary(t *testing.T, label string, got *contractMetrics, points []contractMetricPoint) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: metrics summary missing", label)
	}
	if len(points) == 0 {
		t.Fatalf("%s: tested empty metrics with non-empty summary", label)
	}
	var cpuSum, memSum, diskSum, networkSum float64
	for _, point := range points {
		cpuSum += point.CPU
		memSum += point.Memory
		diskSum += point.DiskIO
		networkSum += point.Network
	}
	samples := len(points)
	want := contractMetrics{
		WindowSeconds: contractWindowSeconds,
		Samples:       samples,
		CPU:           cpuSum / float64(samples),
		Memory:        memSum / float64(samples),
		DiskIO:        diskSum / float64(samples),
		Network:       networkSum / float64(samples),
	}
	if got.WindowSeconds != want.WindowSeconds {
		t.Fatalf("%s: window_seconds = %d, want %d", label, got.WindowSeconds, want.WindowSeconds)
	}
	if got.Samples != want.Samples {
		t.Fatalf("%s: samples = %d, want %d", label, got.Samples, want.Samples)
	}
	if !contractApproxEqual(got.CPU, want.CPU) {
		t.Fatalf("%s: cpu = %v, want %v", label, got.CPU, want.CPU)
	}
	if !contractApproxEqual(got.Memory, want.Memory) {
		t.Fatalf("%s: memory = %v, want %v", label, got.Memory, want.Memory)
	}
	if !contractApproxEqual(got.DiskIO, want.DiskIO) {
		t.Fatalf("%s: disk_io = %v, want %v", label, got.DiskIO, want.DiskIO)
	}
	if !contractApproxEqual(got.Network, want.Network) {
		t.Fatalf("%s: network = %v, want %v", label, got.Network, want.Network)
	}
}

func contractAssertOptionalListMetrics(t *testing.T, label string, item map[string]json.RawMessage, points []contractMetricPoint) {
	t.Helper()
	rawMetrics, hasMetrics := item["metrics"]
	if len(points) == 0 {
		if hasMetrics {
			t.Fatalf("%s: empty history must omit metrics, got %s", label, rawMetrics)
		}
		return
	}
	if !hasMetrics || string(rawMetrics) == "null" {
		return
	}
	var summary contractMetrics
	if err := json.Unmarshal(rawMetrics, &summary); err != nil {
		t.Fatalf("%s: decode metrics summary: %v", label, err)
	}
	contractAssertMetricsSummary(t, label, &summary, points)
}

func contractJSONEqual(t *testing.T, label string, got json.RawMessage, want string) {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("%s: decode got JSON: %v", label, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("%s: decode want JSON: %v", label, err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("%s: JSON = %s, want %s", label, string(got), want)
	}
}

func contractAssertVMCompatFields(t *testing.T, label string, rawItem map[string]json.RawMessage, id int64, seed contractVMSeed) {
	t.Helper()
	var got contractVM
	encoded, err := json.Marshal(rawItem)
	if err != nil {
		t.Fatalf("%s: re-encode raw item: %v", label, err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("%s: decode vm: %v", label, err)
	}
	if got.ID != id || got.OwnerUsername != seed.OwnerUsername || got.ClusterKey != seed.ClusterKey || got.VMID != seed.VMID {
		t.Fatalf("%s: identity fields = (%d,%q,%q,%d), want (%d,%q,%q,%d)",
			label, got.ID, got.OwnerUsername, got.ClusterKey, got.VMID, id, seed.OwnerUsername, seed.ClusterKey, seed.VMID)
	}
	if got.VMName != seed.VMName || got.IP != seed.IP || got.Node != seed.Node || got.TargetNode != seed.TargetNode {
		t.Fatalf("%s: network/name fields = (%q,%q,%q,%q), want (%q,%q,%q,%q)",
			label, got.VMName, got.IP, got.Node, got.TargetNode, seed.VMName, seed.IP, seed.Node, seed.TargetNode)
	}
	if !reflect.DeepEqual(got.SSHKeys, seed.SSHKeys) {
		t.Fatalf("%s: sshkeys = %v, want %v", label, got.SSHKeys, seed.SSHKeys)
	}
	wantShared := seed.SharedUsernames
	if wantShared == nil {
		wantShared = []string{}
	}
	if !reflect.DeepEqual(got.SharedUsernames, wantShared) {
		t.Fatalf("%s: shared_usernames = %v, want %v", label, got.SharedUsernames, wantShared)
	}
	if got.SecurityGroupName != seed.SecurityGroupName || got.UESTCRestricted != seed.UESTCRestricted ||
		got.QuotaExempt != seed.QuotaExempt || got.Managed != seed.Managed || got.TaskQueuePaused != seed.TaskQueuePaused {
		t.Fatalf("%s: flags/group mismatch: got sg=%q uestc=%v exempt=%v managed=%v paused=%v",
			label, got.SecurityGroupName, got.UESTCRestricted, got.QuotaExempt, got.Managed, got.TaskQueuePaused)
	}
	contractJSONEqual(t, label+" config", got.Config, seed.Config)
	contractJSONEqual(t, label+" prefer_status", got.PreferStatus, seed.PreferStatus)
	contractJSONEqual(t, label+" real_status", got.RealStatus, seed.RealStatus)
	if got.SyncState != seed.SyncState || got.Version != seed.Version || got.CreatedAt != seed.CreatedAt || got.UpdatedAt != seed.UpdatedAt {
		t.Fatalf("%s: sync/version/timestamps = (%q,%d,%q,%q), want (%q,%d,%q,%q)",
			label, got.SyncState, got.Version, got.CreatedAt, got.UpdatedAt,
			seed.SyncState, seed.Version, seed.CreatedAt, seed.UpdatedAt)
	}
	if seed.SyncError == nil {
		if got.SyncError != nil {
			t.Fatalf("%s: sync_error = %q, want nil", label, *got.SyncError)
		}
	} else if got.SyncError == nil || *got.SyncError != *seed.SyncError {
		t.Fatalf("%s: sync_error = %v, want %q", label, got.SyncError, *seed.SyncError)
	}
	if got.DeletedAt != nil || got.DeleteRequestedAt != nil || got.DeleteExecuteAfter != nil {
		t.Fatalf("%s: active VM unexpectedly has delete metadata", label)
	}
}

func TestContractVMListInventoryFieldsAndOmissions(t *testing.T) {
	f := newContractFixture(t)

	rec := f.request(http.MethodGet, "/api/vms", "alice")
	contractRequireStatus(t, rec, http.StatusOK)
	body := rec.Body.String()
	if strings.Contains(body, contractAlicePassword) {
		t.Fatalf("list response leaked owner password: %s", body)
	}
	if strings.Contains(body, `"disk_read"`) || strings.Contains(body, `"disk_write"`) {
		t.Fatalf("list response included raw history point fields: %s", body)
	}
	items := contractDecodeItems(t, rec.Body.Bytes())
	contractAssertItemIDs(t, items, []int64{
		f.ids[contractBobSharedAlice],
		f.ids[contractAliceEmpty],
		f.ids[contractAliceAlpha],
		f.ids[contractAliceBeta],
	})

	rawByLabel := make(map[string]map[string]json.RawMessage)
	for _, item := range items {
		contractAssertListOmissions(t, item)
		var vm contractVM
		raw, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &vm); err != nil {
			t.Fatal(err)
		}
		label := f.byID[vm.ID]
		if label == "" {
			t.Fatalf("unexpected VM id %d in alice list", vm.ID)
		}
		rawByLabel[label] = item
		contractAssertOptionalListMetrics(t, label, item, f.points[label])
	}

	contractAssertVMCompatFields(t, contractAliceAlpha, rawByLabel[contractAliceAlpha], f.ids[contractAliceAlpha], f.seeds[contractAliceAlpha])

	// Shared membership is an exact username match, not a substring match.
	carolRec := f.request(http.MethodGet, "/api/vms", "carol")
	contractRequireStatus(t, carolRec, http.StatusOK)
	carolItems := contractDecodeItems(t, carolRec.Body.Bytes())
	contractAssertItemIDs(t, carolItems, []int64{
		f.ids[contractAliceEmpty],
		f.ids[contractAliceAlpha],
	})
	for _, item := range carolItems {
		contractAssertListOmissions(t, item)
		var vm contractVM
		raw, _ := json.Marshal(item)
		_ = json.Unmarshal(raw, &vm)
		contractAssertOptionalListMetrics(t, f.byID[vm.ID], item, f.points[f.byID[vm.ID]])
	}

	// Admin calls to the normal endpoint must not gain extra visibility.
	adminRec := f.request(http.MethodGet, "/api/vms", "admin")
	contractRequireStatus(t, adminRec, http.StatusOK)
	adminItems := contractDecodeItems(t, adminRec.Body.Bytes())
	contractAssertItemIDs(t, adminItems, []int64{f.ids[contractAdminOwn]})
	for _, item := range adminItems {
		contractAssertListOmissions(t, item)
		contractAssertOptionalListMetrics(t, contractAdminOwn, item, f.points[contractAdminOwn])
	}

	unauth := f.request(http.MethodGet, "/api/vms", "")
	contractRequireStatus(t, unauth, http.StatusUnauthorized)
}

func TestContractAdminVMListInventoryAndMetrics(t *testing.T) {
	f := newContractFixture(t)

	forbidden := f.request(http.MethodGet, "/api/admin/vms", "alice")
	contractRequireStatus(t, forbidden, http.StatusForbidden)
	if strings.Contains(forbidden.Body.String(), `"metrics_history"`) || strings.Contains(forbidden.Body.String(), contractAlicePassword) {
		t.Fatalf("forbidden admin response leaked VM data: %s", forbidden.Body.String())
	}

	rec := f.request(http.MethodGet, "/api/admin/vms", "admin")
	contractRequireStatus(t, rec, http.StatusOK)
	body := rec.Body.String()
	if strings.Contains(body, `"metrics_history"`) || strings.Contains(body, `"disk_read"`) || strings.Contains(body, `"disk_write"`) {
		t.Fatalf("admin list response included raw history: %s", body)
	}
	if strings.Contains(body, contractAlicePassword) {
		t.Fatalf("admin list response leaked password: %s", body)
	}
	items := contractDecodeItems(t, rec.Body.Bytes())
	orderedLabels := []string{
		contractAdminOwn,
		contractBobSharedAlice,
		contractBobUnmanaged,
		contractBobSharedSubstr,
		contractAliceEmpty,
		contractAliceAlpha,
		contractAliceUnmanaged,
		contractBobPrivate,
		contractAliceBeta,
	}
	wantIDs := make([]int64, 0, len(orderedLabels))
	for _, label := range orderedLabels {
		wantIDs = append(wantIDs, f.ids[label])
	}
	contractAssertItemIDs(t, items, wantIDs)

	for _, item := range items {
		contractAssertListOmissions(t, item)
		var vm contractVM
		raw, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &vm); err != nil {
			t.Fatal(err)
		}
		label := f.byID[vm.ID]
		if label == "" {
			t.Fatalf("unexpected VM id %d in admin list", vm.ID)
		}
		points := f.points[label]
		if len(points) == 0 {
			if rawMetrics, ok := item["metrics"]; ok {
				t.Fatalf("%s: empty history must omit metrics, got %s", label, rawMetrics)
			}
			if vm.Metrics != nil {
				t.Fatalf("%s: empty history decoded non-nil metrics", label)
			}
		} else {
			rawMetrics, ok := item["metrics"]
			if !ok {
				t.Fatalf("%s: non-empty history missing metrics summary", label)
			}
			if vm.Metrics == nil {
				t.Fatalf("%s: metrics summary missing after decode", label)
			}
			contractAssertMetricsSummary(t, label, vm.Metrics, points)
			// Ensure summary contains only the contract keys (no raw history fields).
			var metricsObj map[string]json.RawMessage
			if err := json.Unmarshal(rawMetrics, &metricsObj); err != nil {
				t.Fatalf("%s: decode metrics object: %v", label, err)
			}
			for _, key := range []string{"window_seconds", "samples", "cpu", "memory", "disk_io", "network"} {
				if _, ok := metricsObj[key]; !ok {
					t.Fatalf("%s: metrics missing %q: %s", label, key, rawMetrics)
				}
			}
			for _, forbiddenKey := range []string{"disk_read", "disk_write", "time"} {
				if _, ok := metricsObj[forbiddenKey]; ok {
					t.Fatalf("%s: metrics leaked raw field %q: %s", label, forbiddenKey, rawMetrics)
				}
			}
		}
		if vm.Managed != f.seeds[label].Managed {
			t.Fatalf("%s: managed = %v, want %v", label, vm.Managed, f.seeds[label].Managed)
		}
	}
}

func contractAssertHistoryMatches(t *testing.T, label string, rawHistory json.RawMessage, expected []contractMetricPoint) {
	t.Helper()
	var rawPoints []map[string]json.RawMessage
	if err := json.Unmarshal(rawHistory, &rawPoints); err != nil {
		t.Fatalf("%s: decode metrics_history: %v; raw=%s", label, err, string(rawHistory))
	}
	if len(rawPoints) != len(expected) {
		t.Fatalf("%s: metrics_history len = %d, want %d", label, len(rawPoints), len(expected))
	}
	for i, rawPoint := range rawPoints {
		for _, key := range []string{"time", "cpu", "memory", "disk_read", "disk_write", "disk_io", "network"} {
			if _, ok := rawPoint[key]; !ok {
				t.Fatalf("%s: point %d missing %q: %v", label, i, key, rawPoint)
			}
		}
		var got contractMetricPoint
		encoded, _ := json.Marshal(rawPoint)
		if err := json.Unmarshal(encoded, &got); err != nil {
			t.Fatalf("%s: point %d decode: %v", label, i, err)
		}
		want := expected[i]
		if got.Time != want.Time {
			t.Fatalf("%s: point %d time = %q, want %q", label, i, got.Time, want.Time)
		}
		for field, values := range map[string][2]float64{
			"cpu":        {got.CPU, want.CPU},
			"memory":     {got.Memory, want.Memory},
			"disk_read":  {got.DiskRead, want.DiskRead},
			"disk_write": {got.DiskWrite, want.DiskWrite},
			"disk_io":    {got.DiskIO, want.DiskIO},
			"network":    {got.Network, want.Network},
		} {
			if !contractApproxEqual(values[0], values[1]) {
				t.Fatalf("%s: point %d %s = %v, want %v", label, i, field, values[0], values[1])
			}
		}
	}
}

func contractAssertDetailTasks(t *testing.T, label string, rawTasks json.RawMessage) {
	t.Helper()
	var tasks []contractVMDetailTask
	if err := json.Unmarshal(rawTasks, &tasks); err != nil {
		t.Fatalf("%s: decode tasks: %v; raw=%s", label, err, string(rawTasks))
	}
	if len(tasks) != 1 {
		t.Fatalf("%s: tasks len = %d, want 1", label, len(tasks))
	}
	task := tasks[0]
	if task.Seq != 1 || task.Kind != "power" || task.Status != "done" || task.AttemptCount != 2 {
		t.Fatalf("%s: task = %+v", label, task)
	}
	contractJSONEqual(t, label+" task payload", task.Payload, `{"power":"running"}`)
}

func contractDetailPassword(t *testing.T, label string, item map[string]json.RawMessage) string {
	t.Helper()
	rawPassword, ok := item["password"]
	if !ok {
		return ""
	}
	var password string
	if err := json.Unmarshal(rawPassword, &password); err != nil {
		t.Fatalf("%s: decode password: %v", label, err)
	}
	return password
}

func TestContractVMDetailPermissionsCredentialsAndHistory(t *testing.T) {
	f := newContractFixture(t)
	vmID := f.ids[contractAliceAlpha]
	path := fmt.Sprintf("/api/vms/%d", vmID)

	unauth := f.request(http.MethodGet, path, "")
	contractRequireStatus(t, unauth, http.StatusUnauthorized)
	if strings.Contains(unauth.Body.String(), contractAlicePassword) {
		t.Fatalf("unauthenticated detail leaked password: %s", unauth.Body.String())
	}

	ownerRec := f.request(http.MethodGet, path, "alice")
	contractRequireStatus(t, ownerRec, http.StatusOK)
	var ownerObj map[string]json.RawMessage
	if err := json.Unmarshal(ownerRec.Body.Bytes(), &ownerObj); err != nil {
		t.Fatalf("decode owner detail: %v", err)
	}
	if got := contractDetailPassword(t, "owner", ownerObj); got != contractAlicePassword {
		t.Fatalf("owner password = %q, want %q", got, contractAlicePassword)
	}
	rawConsole, ok := ownerObj["console_url"]
	if !ok {
		t.Fatalf("owner response missing console_url")
	}
	var consoleURL string
	if err := json.Unmarshal(rawConsole, &consoleURL); err != nil {
		t.Fatalf("decode console_url: %v", err)
	}
	if consoleURL == "" || !strings.Contains(consoleURL, "300") {
		t.Fatalf("owner console_url = %q, want non-empty URL for vmid 300", consoleURL)
	}
	rawHistory, ok := ownerObj["metrics_history"]
	if !ok {
		t.Fatalf("owner detail missing metrics_history")
	}
	contractAssertHistoryMatches(t, "owner", rawHistory, f.points[contractAliceAlpha])
	contractAssertDetailTasks(t, "owner", ownerObj["tasks"])

	var ownerVM contractVM
	if err := json.Unmarshal(ownerRec.Body.Bytes(), &ownerVM); err != nil {
		t.Fatalf("decode owner VM: %v", err)
	}
	if ownerVM.ClusterKey != "alpha" || ownerVM.VMID != 300 || ownerVM.OwnerUsername != "alice" ||
		!reflect.DeepEqual(ownerVM.SharedUsernames, []string{"carol"}) || ownerVM.Config == nil {
		t.Fatalf("owner detail VM compatibility fields mismatch: %+v", ownerVM)
	}

	sharedRec := f.request(http.MethodGet, path, "carol")
	contractRequireStatus(t, sharedRec, http.StatusOK)
	sharedBody := sharedRec.Body.String()
	if strings.Contains(sharedBody, contractAlicePassword) {
		t.Fatalf("shared detail leaked owner password: %s", sharedBody)
	}
	var sharedObj map[string]json.RawMessage
	if err := json.Unmarshal(sharedRec.Body.Bytes(), &sharedObj); err != nil {
		t.Fatalf("decode shared detail: %v", err)
	}
	if got := contractDetailPassword(t, "shared", sharedObj); got != "" {
		t.Fatalf("shared detail password = %q, want empty", got)
	}
	if _, ok := sharedObj["console_url"]; ok {
		t.Fatalf("shared detail serialized console_url: %s", sharedObj["console_url"])
	}
	rawSharedHistory, ok := sharedObj["metrics_history"]
	if !ok {
		t.Fatalf("shared detail missing metrics_history")
	}
	contractAssertHistoryMatches(t, "shared", rawSharedHistory, f.points[contractAliceAlpha])
	contractAssertDetailTasks(t, "shared", sharedObj["tasks"])

	adminRec := f.request(http.MethodGet, path, "admin")
	contractRequireStatus(t, adminRec, http.StatusOK)
	adminBody := adminRec.Body.String()
	if strings.Contains(adminBody, contractAlicePassword) {
		t.Fatalf("admin detail leaked owner password: %s", adminBody)
	}
	var adminObj map[string]json.RawMessage
	if err := json.Unmarshal(adminRec.Body.Bytes(), &adminObj); err != nil {
		t.Fatalf("decode admin detail: %v", err)
	}
	if got := contractDetailPassword(t, "admin", adminObj); got != "" {
		t.Fatalf("admin detail password = %q, want empty for non-owner admin", got)
	}
	if _, ok := adminObj["console_url"]; ok {
		t.Fatalf("admin detail serialized console_url for non-owner: %s", adminObj["console_url"])
	}
	rawAdminHistory, ok := adminObj["metrics_history"]
	if !ok {
		t.Fatalf("admin detail missing metrics_history")
	}
	contractAssertHistoryMatches(t, "admin", rawAdminHistory, f.points[contractAliceAlpha])
	contractAssertDetailTasks(t, "admin", adminObj["tasks"])

	foreign := f.request(http.MethodGet, path, "bob")
	contractRequireStatus(t, foreign, http.StatusForbidden)
	if strings.Contains(foreign.Body.String(), contractAlicePassword) ||
		strings.Contains(foreign.Body.String(), `"metrics_history"`) ||
		strings.Contains(foreign.Body.String(), `"disk_read"`) {
		t.Fatalf("forbidden detail leaked VM data: %s", foreign.Body.String())
	}

	missing := f.request(http.MethodGet, "/api/vms/999999", "alice")
	contractRequireStatus(t, missing, http.StatusNotFound)

	emptyRec := f.request(http.MethodGet, fmt.Sprintf("/api/vms/%d", f.ids[contractAliceEmpty]), "alice")
	contractRequireStatus(t, emptyRec, http.StatusOK)
	var emptyObj map[string]json.RawMessage
	if err := json.Unmarshal(emptyRec.Body.Bytes(), &emptyObj); err != nil {
		t.Fatalf("decode empty detail: %v", err)
	}
	if _, ok := emptyObj["metrics_history"]; ok {
		t.Fatalf("empty detail serialized metrics_history: %s", emptyObj["metrics_history"])
	}
}

func contractStringPtr(value string) *string {
	return &value
}
