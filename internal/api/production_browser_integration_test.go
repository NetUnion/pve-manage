package api

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	"github.com/NetUnion/pve-manage/internal/testutil"
)

const (
	realBrowserClientID     = "browser-integration"
	realBrowserClientSecret = "browser-integration-session-secret"
	realBrowserCookieName   = "pve_browser_session"
)

type realBrowserOIDC struct {
	clientID     string
	clientSecret string
	issuer       string
	key          *rsa.PrivateKey
	server       *httptest.Server
	loginForm    *template.Template

	mu             sync.Mutex
	transactions   map[string]realBrowserAuthorization
	grants         map[string]realBrowserGrant
	authorizations int
	tokenExchanges int
}

type realBrowserAuthorization struct {
	RedirectURI string
	State       string
	Nonce       string
}

type realBrowserGrant struct {
	authorization realBrowserAuthorization
	username      string
	groups        []string
}

func newRealBrowserOIDC(t *testing.T) *realBrowserOIDC {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate fake OIDC RSA key: %v", err)
	}
	provider := &realBrowserOIDC{
		clientID:     realBrowserClientID,
		clientSecret: realBrowserClientSecret,
		key:          key,
		transactions: make(map[string]realBrowserAuthorization),
		grants:       make(map[string]realBrowserGrant),
		loginForm: template.Must(template.New("oidc-login").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Fake OIDC login</title></head>
<body><main><h1>Fake OIDC login</h1>
<form method="post" action="/authorize">
<input type="hidden" name="transaction" value="{{.}}">
<label for="username">OIDC username</label>
<input id="username" name="username" autocomplete="username" required>
<label for="role">OIDC role</label>
<select id="role" name="role"><option value="user">User</option><option value="admin">Administrator</option></select>
<button type="submit">Sign in with fake OIDC</button>
</form></main></body></html>`)),
	}
	provider.server = httptest.NewServer(http.HandlerFunc(provider.serveHTTP))
	provider.issuer = strings.Replace(provider.server.URL, "127.0.0.1", "localhost", 1)
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *realBrowserOIDC) serveHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		realBrowserJSON(w, http.StatusOK, map[string]any{
			"issuer":                                p.issuer,
			"authorization_endpoint":                p.issuer + "/authorize",
			"token_endpoint":                        p.issuer + "/token",
			"jwks_uri":                              p.issuer + "/jwks",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		})
	case "/jwks":
		realBrowserJSON(w, http.StatusOK, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": "browser-integration-key",
			"n":   base64.RawURLEncoding.EncodeToString(p.key.PublicKey.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(p.key.PublicKey.E)).Bytes()),
		}}})
	case "/authorize":
		p.authorize(w, r)
	case "/token":
		p.token(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *realBrowserOIDC) authorize(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		query := r.URL.Query()
		if query.Get("client_id") != p.clientID || query.Get("response_type") != "code" || query.Get("redirect_uri") == "" || query.Get("state") == "" {
			http.Error(w, "invalid authorization request", http.StatusBadRequest)
			return
		}
		transaction := realBrowserRandom()
		p.mu.Lock()
		p.transactions[transaction] = realBrowserAuthorization{
			RedirectURI: query.Get("redirect_uri"),
			State:       query.Get("state"),
			Nonce:       query.Get("nonce"),
		}
		p.mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := p.loginForm.Execute(w, transaction); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid login form", http.StatusBadRequest)
			return
		}
		username := r.Form.Get("username")
		if !config.ValidateUsername(username) {
			http.Error(w, "invalid test username", http.StatusBadRequest)
			return
		}
		transaction := r.Form.Get("transaction")
		p.mu.Lock()
		authorization, ok := p.transactions[transaction]
		delete(p.transactions, transaction)
		p.mu.Unlock()
		if !ok {
			http.Error(w, "unknown or used transaction", http.StatusBadRequest)
			return
		}
		groups := []string{"limited"}
		if r.Form.Get("role") == "admin" {
			groups = append(groups, "integration-admins")
		}
		code := realBrowserRandom()
		p.mu.Lock()
		p.grants[code] = realBrowserGrant{authorization: authorization, username: username, groups: groups}
		p.authorizations++
		p.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, authorization.RedirectURI+"?code="+code+"&state="+authorization.State, http.StatusFound)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *realBrowserOIDC) token(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		realBrowserJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	clientID, clientSecret, ok := r.BasicAuth()
	if !ok {
		clientID, clientSecret = r.Form.Get("client_id"), r.Form.Get("client_secret")
	}
	if clientID != p.clientID || clientSecret != p.clientSecret || r.Form.Get("grant_type") != "authorization_code" {
		realBrowserJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	code := r.Form.Get("code")
	p.mu.Lock()
	grant, ok := p.grants[code]
	delete(p.grants, code)
	p.mu.Unlock()
	if !ok || r.Form.Get("redirect_uri") != grant.authorization.RedirectURI {
		realBrowserJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	idToken, err := p.signIDToken(grant)
	if err != nil {
		realBrowserJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error", "error_description": err.Error()})
		return
	}
	p.mu.Lock()
	p.tokenExchanges++
	p.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	realBrowserJSON(w, http.StatusOK, map[string]any{
		"access_token": realBrowserRandom(),
		"token_type":   "Bearer",
		"expires_in":   300,
		"id_token":     idToken,
	})
}

func (p *realBrowserOIDC) signIDToken(grant realBrowserGrant) (string, error) {
	now := time.Now().UTC()
	claims := map[string]any{
		"iss":                p.issuer,
		"sub":                grant.username,
		"aud":                p.clientID,
		"iat":                now.Unix(),
		"exp":                now.Add(5 * time.Minute).Unix(),
		"preferred_username": grant.username,
		"email":              grant.username + "@example.test",
		"name":               grant.username + " (integration)",
		"groups":             grant.groups,
	}
	if grant.authorization.Nonce != "" {
		claims["nonce"] = grant.authorization.Nonce
	}
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": "browser-integration-key", "typ": "JWT"})
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func (p *realBrowserOIDC) counts() (authorizations, tokenExchanges int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.authorizations, p.tokenExchanges
}

func realBrowserJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func realBrowserRandom() string {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(value)
}

func TestProductionBrowserIntegration(t *testing.T) {
	if os.Getenv("PVE_BROWSER_INTEGRATION") != "1" {
		t.Skip("set PVE_BROWSER_INTEGRATION=1 via scripts/run-browser-integration.sh")
	}
	database := testutil.OpenIsolatedPostgreSQL(t)
	var version, versionNumber int
	if err := database.QueryRowContext(t.Context(), `SELECT current_setting('server_version_num')::int, current_setting('server_version_num')::int / 10000`).Scan(&versionNumber, &version); err != nil {
		t.Fatalf("read PostgreSQL version: %v", err)
	}
	if version != 16 {
		t.Fatalf("browser integration requires isolated PostgreSQL 16, got server_version_num=%d", versionNumber)
	}
	var databaseName string
	if err := database.QueryRowContext(t.Context(), `SELECT current_database()`).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	t.Logf("isolated database=%s, PostgreSQL server_version_num=%d", databaseName, versionNumber)

	provider := newRealBrowserOIDC(t)
	ids := seedRealBrowserVMs(t, database)
	seedRealBrowserClusterOverview(t, database)
	app := newRealBrowserServer(t, provider, database, 3600)
	expiryApp := newRealBrowserServer(t, provider, database, 2)
	assertRealBrowserProductionAssets(t, app.URL)

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "npm", "exec", "--", "playwright", "test", "e2e/real-stack.spec.ts", "--config=playwright.config.ts", "--workers=1")
	command.Dir = filepath.Join(root, "frontend")
	command.Env = append(os.Environ(),
		"E2E_BASE_URL="+app.URL,
		"E2E_REAL_OIDC_URL="+provider.issuer,
		"E2E_REAL_EXPIRY_BASE_URL="+expiryApp.URL,
		"E2E_REAL_COOKIE_NAME="+realBrowserCookieName,
		"E2E_REAL_PRIMARY_VM_ID="+strconv.FormatInt(ids["owner-workstation"], 10),
		"E2E_REAL_PRIVATE_VM_ID="+strconv.FormatInt(ids["other-private"], 10),
		"E2E_REAL_OVER_QUOTA_VM_ID="+strconv.FormatInt(ids["over-quota-exempt"], 10),
		"E2E_REAL_REMOVABLE_VM_ID="+strconv.FormatInt(ids["removable-exempt"], 10),
	)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	runErr := command.Run()
	authorizations, tokenExchanges := provider.counts()
	t.Logf("fake OIDC completed authorizations=%d token exchanges=%d", authorizations, tokenExchanges)
	if runErr != nil {
		t.Fatalf("production browser integration failed: %v", runErr)
	}
	var created, provision int
	if err := database.QueryRow(`SELECT COUNT(DISTINCT v.id),count(t.id) FROM vms v LEFT JOIN vm_tasks t ON v.id=t.vm_id AND t.kind='provision' WHERE v.owner_username='creator'`).Scan(&created, &provision); err != nil || created != 2 || provision != 2 {
		t.Fatalf("VMs=%d provision=%d err=%v", created, provision, err)
	}
}

func newRealBrowserServer(t *testing.T, provider *realBrowserOIDC, database *sql.DB, maxAge int) *httptest.Server {
	t.Helper()
	httpServer := httptest.NewUnstartedServer(nil)
	cfg := loadRealBrowserConfig(t, provider.issuer, "http://"+httpServer.Listener.Addr().String(), maxAge)
	application, err := NewServer(t.Context(), slog.New(slog.NewTextHandler(os.Stderr, nil)), cfg, database)
	if err != nil {
		httpServer.Close()
		t.Fatalf("construct real application handler: %v", err)
	}
	httpServer.Config.Handler = application.Handler()
	httpServer.Start()
	t.Cleanup(httpServer.Close)
	return httpServer
}

func loadRealBrowserConfig(t *testing.T, issuer, baseURL string, maxAge int) *config.App {
	t.Helper()
	directory := t.TempDir()
	rootYAML := `
cluster:
  alpha:
    name: Browser Integration Alpha
    limit: 100
    start_vmid: 1000
    cpu:
      standard:
        name: Standard
        limit: 8
        memory_limit: 16
        node: [pve-a, pve-b]
    storage:
      local:
        name: Local
        limit: 100
        node: [pve-a, pve-b]
      shared-nas:
        name: Integration NAS
        limit: 1000
        node: [pve-a, pve-b]
    network:
      uestc: choose
      bridge:
        vmbr0:
          ipv4:
            type: static
            start_ip: 10.250.0.10
            cidr: 24
            gateway: 10.250.0.1
          ipv6:
            type: slaac
          ipfilter: []
user:
  admin_group: [integration-admins]
  limit:
    limited:
      number: 3
      cpu: 3
      memory: 4
      storage: 60
      security_group: 5
      uestc: choose
`
	oidcYAML := fmt.Sprintf(`
issuer: %q
client_id: %q
client_secret: %q
redirect_url: %q
scopes: [openid, profile, email, groups]
claims:
  username: preferred_username
  email: email
  name: name
  groups: groups
session:
  cookie_name: %q
  cookie_secure: false
  cookie_same_site: strict
  max_age_seconds: %d
  session_secret: %q
`, issuer, realBrowserClientID, realBrowserClientSecret, baseURL+"/auth/callback", realBrowserCookieName, maxAge, realBrowserRandom())
	tokenYAML := `
cluster:
  alpha:
    site: http://127.0.0.1:1
    token: unused-browser-integration-token
`
	paths := map[string]string{
		"config.yaml": rootYAML,
		"oidc.yaml":   oidcYAML,
		"token.yaml":  tokenYAML,
	}
	for name, contents := range paths {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	cfg, err := config.Load(config.Runtime{
		ConfigPath: filepath.Join(directory, "config.yaml"),
		OIDCPath:   filepath.Join(directory, "oidc.yaml"),
		TokenPath:  filepath.Join(directory, "token.yaml"),
	})
	if err != nil {
		t.Fatalf("load browser integration YAML: %v", err)
	}
	return cfg
}

func assertRealBrowserProductionAssets(t *testing.T, baseURL string) {
	t.Helper()
	response, err := http.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("load production index: %v", err)
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	_ = response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), `type="module"`) || !strings.Contains(string(body), `src="/assets/main-`) {
		t.Fatalf("embedded index is not a Vue production build (status %d): %s", response.StatusCode, body)
	}
	t.Log("serving embedded Vite production index and hashed module assets")
}

func seedRealBrowserVMs(t *testing.T, database *sql.DB) map[string]int64 {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, username := range []string{"owner-user", "shared-user", "other-user", "removable-user", "creator"} {
		if _, err := database.ExecContext(t.Context(), `
			INSERT INTO users(username, email, name, groups_json, is_active, is_admin, created_at, updated_at)
			VALUES($1, $2, $3, '["limited"]', 1, 0, $4, $4)
		`, username, username+"@example.test", username, now); err != nil {
			t.Fatalf("seed user %s: %v", username, err)
		}
	}

	if _, err := database.Exec(`INSERT INTO security_groups(owner_username,name,rules_json,policy_in,policy_out,created_at,updated_at)
 VALUES('creator','default-sg','[]','accept','accept',$1,$1)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO templates(cluster_key,template_vmid,name,real_status_json,last_seen_at,created_at,updated_at)
 VALUES('alpha',9001,'base','{"target_node":"pve-a"}',$1,$1,$1)`, now); err != nil {
		t.Fatal(err)
	}
	type vmSeed struct {
		name        string
		vmid        int
		owner       string
		shared      []string
		quotaExempt bool
		password    string
		cpu, memory int
		disk        int
	}
	seeds := []vmSeed{
		{name: "owner-workstation", vmid: 1101, owner: "owner-user", shared: []string{"shared-user"}, password: "owner-integration-password", cpu: 1, memory: 1, disk: 10},
		{name: "other-private", vmid: 1102, owner: "other-user", password: "other-integration-password", cpu: 1, memory: 1, disk: 10},
		{name: "over-quota-exempt", vmid: 1103, owner: "owner-user", quotaExempt: true, password: "over-quota-password", cpu: 4, memory: 8, disk: 40},
		{name: "removable-exempt", vmid: 1104, owner: "removable-user", quotaExempt: true, password: "removable-password", cpu: 1, memory: 2, disk: 20},
	}
	ids := make(map[string]int64, len(seeds))
	for _, seed := range seeds {
		shared, _ := json.Marshal(seed.shared)
		configJSON := fmt.Sprintf(`{"cpu_key":"standard","cpu_cores":%d,"memory_gb":%d,"disk_gb":%d,"storage_key":"local","bridge_key":"vmbr0","boot_order":"scsi0"}`, seed.cpu, seed.memory, seed.disk)
		preferJSON := fmt.Sprintf(`{"power":"stopped","generation":1,"quota_exempt":%t}`, seed.quotaExempt)
		var id int64
		if err := database.QueryRowContext(t.Context(), `
			INSERT INTO vms (
				owner_username, cluster_key, vmid, vmname, ip, node, target_node, password,
				sshkeys_json, shared_usernames_json, security_group_name,
				uestc_restricted, quota_exempt, managed, task_queue_paused,
				config_json, prefer_status_json, real_status_json,
				sync_state, sync_error, version, created_at, updated_at,
				deleted_at, delete_requested_at, delete_execute_after, metrics_json
			) VALUES(
				$1, 'alpha', $2, $3, $4, 'pve-a', '', $5,
				'[]', $6, '', 0, $7, 1, 0,
				$8, $9, '{"power":"stopped","status":"stopped","node":"pve-a"}',
				'synced', NULL, 1, $10, $10, NULL, NULL, NULL, '[]'
			) RETURNING id
		`, seed.owner, seed.vmid, seed.name, fmt.Sprintf("10.250.0.%d/24", seed.vmid-1000), seed.password,
			string(shared), realBrowserBool(seed.quotaExempt), configJSON, preferJSON, now).Scan(&id); err != nil {
			t.Fatalf("seed VM %s: %v", seed.name, err)
		}
		ids[seed.name] = id
	}
	if _, err := database.Exec(`INSERT INTO vm_tasks(vm_id,seq,kind,payload_json,status,attempt_count,created_at,updated_at,started_at,finished_at)
 VALUES($1,1,'power','{"power":"stopped"}','done',1,$2,$2,$2,$2)`, ids["other-private"], now); err != nil {
		t.Fatal(err)
	}
	return ids
}

func seedRealBrowserClusterOverview(t *testing.T, database *sql.DB) {
	t.Helper()
	const gib int64 = 1024 * 1024 * 1024
	recordedAt := time.Now().UTC().Truncate(time.Second)
	type nodeSeed struct {
		name, status, model string
		cpus                int
		cpuRatio            float64
		memUsed, memTotal   int64
		vmCount             int
	}
	nodes := []nodeSeed{
		{name: "pve-a", status: "online", model: "Browser Integration CPU", cpus: 32, cpuRatio: 0.25, memUsed: 32 * gib, memTotal: 128 * gib, vmCount: 12},
		{name: "pve-b", status: "offline", model: "Browser Integration CPU", cpus: 32, cpuRatio: 0, memUsed: 0, memTotal: 128 * gib, vmCount: 4},
	}
	for _, node := range nodes {
		samples := []struct {
			at       time.Time
			cpuRatio float64
			memUsed  int64
		}{
			{at: recordedAt.Add(-time.Hour), cpuRatio: node.cpuRatio / 2, memUsed: node.memUsed / 2},
			{at: recordedAt, cpuRatio: node.cpuRatio, memUsed: node.memUsed},
		}
		for _, sample := range samples {
			if _, err := database.ExecContext(t.Context(), `
				INSERT INTO cluster_node_samples(
					cluster_key,node,status,cpu_model,cpus,cpu_ratio,mem_used,mem_total,recorded_at
				) VALUES('alpha',$1,$2,$3,$4,$5,$6,$7,$8)
			`, node.name, node.status, node.model, node.cpus, sample.cpuRatio, sample.memUsed, node.memTotal, sample.at); err != nil {
				t.Fatalf("seed cluster node %s at %s: %v", node.name, sample.at, err)
			}
		}
		if _, err := database.ExecContext(t.Context(), `
			INSERT INTO cluster_node_vm_counts(cluster_key,node,vm_count,recorded_at)
			VALUES('alpha',$1,$2,$3)
		`, node.name, node.vmCount, recordedAt); err != nil {
			t.Fatalf("seed VM count for %s: %v", node.name, err)
		}
	}
	type storageSeed struct {
		key, identityNode, storageType string
		shared                         bool
		nodes, availableNodes          string
		used, total                    int64
	}
	storages := []storageSeed{
		{key: "local", identityNode: "pve-a", storageType: "zfs", nodes: `["pve-a"]`, availableNodes: `["pve-a"]`, used: 75 * gib, total: 100 * gib},
		{key: "local", identityNode: "pve-b", storageType: "zfs", nodes: `["pve-b"]`, availableNodes: `[]`, used: 40 * gib, total: 100 * gib},
		{key: "shared-nas", storageType: "nfs", shared: true, nodes: `["pve-a","pve-b"]`, availableNodes: `["pve-a"]`, used: 250 * gib, total: 1000 * gib},
		{key: "raw-pve-b", identityNode: "pve-b", storageType: "dir", nodes: `["pve-b"]`, availableNodes: `[]`, used: 60 * gib, total: 100 * gib},
	}
	for _, storage := range storages {
		for _, sample := range []struct {
			at   time.Time
			used int64
		}{
			{at: recordedAt.Add(-time.Hour), used: storage.used / 2},
			{at: recordedAt, used: storage.used},
		} {
			if _, err := database.ExecContext(t.Context(), `
				INSERT INTO cluster_storage_samples(
					cluster_key,storage_key,identity_node,storage_type,shared,nodes_json,
					available_nodes_json,used,total,recorded_at
				) VALUES('alpha',$1,$2,$3,$4,$5,$6,$7,$8,$9)
			`, storage.key, storage.identityNode, storage.storageType, storage.shared, storage.nodes,
				storage.availableNodes, sample.used, storage.total, sample.at); err != nil {
				t.Fatalf("seed cluster storage %s/%s at %s: %v", storage.key, storage.identityNode, sample.at, err)
			}
		}
	}
	if _, err := database.ExecContext(t.Context(), `
		INSERT INTO cluster_overview_state(cluster_key,nodes_at,storage_at,vms_at)
		VALUES('alpha',$1,$1,$1)
	`, recordedAt); err != nil {
		t.Fatalf("seed cluster overview state: %v", err)
	}
}

func realBrowserBool(value bool) int {
	if value {
		return 1
	}
	return 0
}
