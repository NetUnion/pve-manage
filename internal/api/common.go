package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NetUnion/pve-manage/internal/config"
	"github.com/NetUnion/pve-manage/internal/model"
	"golang.org/x/crypto/ssh"
)

var (
	sgNamePattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}[a-z0-9]$|^[a-z0-9]$`)
	usernameTokenRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,30}[a-z0-9]$`)
)

const (
	nodePlacementCPUWeight = 0.35
	nodePlacementMemWeight = 0.65
	vmMetricsWindowSeconds = 30 * 24 * 60 * 60
)

type apiError struct {
	Error string `json:"error"`
}

type userEnvelope struct {
	Username string        `json:"username"`
	Email    string        `json:"email"`
	Name     string        `json:"name"`
	Groups   []string      `json:"groups"`
	IsAdmin  bool          `json:"is_admin"`
	Quota    quotaEnvelope `json:"quota"`
	Usage    usageEnvelope `json:"usage"`
}

type quotaEnvelope struct {
	Number        int    `json:"number"`
	CPU           int    `json:"cpu"`
	Memory        int    `json:"memory"`
	Storage       int    `json:"storage"`
	SecurityGroup int    `json:"security_group"`
	UESTC         string `json:"uestc"`
}

type usageEnvelope struct {
	Count         int `json:"count"`
	CPU           int `json:"cpu"`
	Memory        int `json:"memory"`
	Storage       int `json:"storage"`
	SecurityGroup int `json:"security_group"`
}

type vmSummary struct {
	ID                 int64           `json:"id"`
	OwnerUsername      string          `json:"owner_username"`
	ClusterKey         string          `json:"cluster_key"`
	VMID               int             `json:"vmid"`
	VMName             string          `json:"vmname"`
	IP                 string          `json:"ip"`
	Node               string          `json:"node"`
	TargetNode         string          `json:"target_node"`
	Password           string          `json:"-"`
	SSHKeys            []string        `json:"sshkeys"`
	SharedUsernames    []string        `json:"shared_usernames"`
	SecurityGroupName  string          `json:"security_group_name"`
	UESTCRestricted    bool            `json:"uestc_restricted"`
	QuotaExempt        bool            `json:"quota_exempt"`
	Managed            bool            `json:"managed"`
	TaskQueuePaused    bool            `json:"task_queue_paused"`
	Config             json.RawMessage `json:"config"`
	PreferStatus       json.RawMessage `json:"prefer_status"`
	RealStatus         json.RawMessage `json:"real_status"`
	SyncState          string          `json:"sync_state"`
	SyncError          *string         `json:"sync_error,omitempty"`
	Version            int             `json:"version"`
	CreatedAt          string          `json:"created_at"`
	UpdatedAt          string          `json:"updated_at"`
	DeletedAt          *string         `json:"deleted_at,omitempty"`
	DeleteRequestedAt  *string         `json:"delete_requested_at,omitempty"`
	DeleteStartedAt    *string         `json:"delete_started_at,omitempty"`
	DeleteExecuteAfter *string         `json:"delete_execute_after,omitempty"`
	Metrics            *vmMetrics      `json:"metrics,omitempty"`
	MetricsHistory     []vmMetricPoint `json:"metrics_history,omitempty"`
}

type vmMetrics struct {
	WindowSeconds int     `json:"window_seconds"`
	Samples       int     `json:"samples"`
	CPU           float64 `json:"cpu"`
	Memory        float64 `json:"memory"`
	DiskIO        float64 `json:"disk_io"`
	Network       float64 `json:"network"`
}

type vmMetricPoint struct {
	Time      string  `json:"time"`
	CPU       float64 `json:"cpu"`
	Memory    float64 `json:"memory"`
	DiskRead  float64 `json:"disk_read,omitempty"`
	DiskWrite float64 `json:"disk_write,omitempty"`
	DiskIO    float64 `json:"disk_io"`
	Network   float64 `json:"network"`
}

type vmTaskSummary struct {
	ID           int64           `json:"id"`
	VMID         int64           `json:"vm_id"`
	Seq          int             `json:"seq"`
	Kind         string          `json:"kind"`
	Payload      json.RawMessage `json:"payload"`
	Status       string          `json:"status"`
	Error        *string         `json:"error,omitempty"`
	AttemptCount int             `json:"attempt_count"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
	StartedAt    *string         `json:"started_at,omitempty"`
	FinishedAt   *string         `json:"finished_at,omitempty"`
}

type adminVMTaskSummary struct {
	ID            int64           `json:"id"`
	VMRecordID    int64           `json:"vm_id"`
	Seq           int             `json:"seq"`
	Kind          string          `json:"kind"`
	Payload       json.RawMessage `json:"payload"`
	Status        string          `json:"status"`
	Error         *string         `json:"error,omitempty"`
	AttemptCount  int             `json:"attempt_count"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
	StartedAt     *string         `json:"started_at,omitempty"`
	FinishedAt    *string         `json:"finished_at,omitempty"`
	OwnerUsername string          `json:"owner_username"`
	ClusterKey    string          `json:"cluster_key"`
	VMID          int             `json:"vmid"`
	VMName        string          `json:"vmname"`
	Node          string          `json:"node"`
	Managed       bool            `json:"managed"`
	QuotaExempt   bool            `json:"quota_exempt"`
	SyncState     string          `json:"sync_state"`
}

type maintenanceTaskSummary struct {
	ID         int64           `json:"id"`
	Kind       string          `json:"kind"`
	Payload    json.RawMessage `json:"payload"`
	Status     string          `json:"status"`
	Error      *string         `json:"error,omitempty"`
	CreatedAt  string          `json:"created_at"`
	UpdatedAt  string          `json:"updated_at"`
	StartedAt  *string         `json:"started_at,omitempty"`
	FinishedAt *string         `json:"finished_at,omitempty"`
}

type securityGroupSummary struct {
	ID            int64           `json:"id"`
	OwnerUsername string          `json:"owner_username"`
	Name          string          `json:"name"`
	Rules         json.RawMessage `json:"rules"`
	PolicyIn      string          `json:"policy_in"`
	PolicyOut     string          `json:"policy_out"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
}

type sshKeySummary struct {
	ID            int64  `json:"id"`
	OwnerUsername string `json:"owner_username"`
	Name          string `json:"name"`
	PublicKey     string `json:"public_key"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type templateSummary struct {
	ID           int64           `json:"id"`
	ClusterKey   string          `json:"cluster_key"`
	TemplateVMID int             `json:"template_vmid"`
	Name         string          `json:"name"`
	Description  *string         `json:"description,omitempty"`
	OSType       *string         `json:"os_type,omitempty"`
	RealStatus   json.RawMessage `json:"real_status"`
	LastSeenAt   string          `json:"last_seen_at"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
}

type nodePlacementCandidate struct {
	Node         string
	AllocatedCPU int
	AllocatedMem int
	RequestedCPU int
	RequestedMem int
	CPULimit     int
	MemoryLimit  int
}

type quota struct {
	Number        int
	CPU           int
	Memory        int
	Storage       int
	SecurityGroup int
	UESTC         string
}

func (s *Server) jsonError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, apiError{Error: msg})
}

func decodeJSONBody(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func parseJSONStrings(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func mustJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func rawJSONFromString(raw string) json.RawMessage {
	if raw == "" {
		return json.RawMessage("null")
	}
	return json.RawMessage(raw)
}

func normalizeFirewallPolicyDisplay(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "drop":
		return "drop"
	case "accept":
		return "accept"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func (s *Server) loadVMTasks(ctx context.Context, vmID int64) ([]vmTaskSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, vm_id, seq, kind, payload_json, status, error, attempt_count, created_at, updated_at, started_at, finished_at
		FROM vm_tasks
		WHERE vm_id = $1 AND status <> 'canceled'
		ORDER BY seq, id
	`, vmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]vmTaskSummary, 0)
	for rows.Next() {
		var item vmTaskSummary
		var payloadRaw string
		var startedAt sql.NullString
		var finishedAt sql.NullString
		if err := rows.Scan(&item.ID, &item.VMID, &item.Seq, &item.Kind, &payloadRaw, &item.Status, &item.Error, &item.AttemptCount, &item.CreatedAt, &item.UpdatedAt, &startedAt, &finishedAt); err != nil {
			return nil, err
		}
		item.Payload = rawJSONFromString(payloadRaw)
		if startedAt.Valid {
			value := startedAt.String
			item.StartedAt = &value
		}
		if finishedAt.Valid {
			value := finishedAt.String
			item.FinishedAt = &value
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) loadAllVMTasks(ctx context.Context, includeCompleted bool) ([]adminVMTaskSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			vt.id, vt.vm_id, vt.seq, vt.kind, vt.payload_json, vt.status, vt.error, vt.attempt_count, vt.created_at, vt.updated_at, vt.started_at, vt.finished_at,
			v.owner_username, v.cluster_key, v.vmid, v.vmname, COALESCE(v.node,''), v.managed, v.quota_exempt, v.sync_state
		FROM vm_tasks vt
		JOIN vms v ON v.id = vt.vm_id
		WHERE vt.status <> 'canceled'
		  AND ($1 = 1 OR vt.status <> 'done')
		ORDER BY vt.created_at DESC, vt.id DESC
	`, boolToInt(includeCompleted))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]adminVMTaskSummary, 0)
	for rows.Next() {
		var item adminVMTaskSummary
		var payloadRaw string
		var startedAt sql.NullString
		var finishedAt sql.NullString
		if err := rows.Scan(
			&item.ID, &item.VMRecordID, &item.Seq, &item.Kind, &payloadRaw, &item.Status, &item.Error, &item.AttemptCount, &item.CreatedAt, &item.UpdatedAt, &startedAt, &finishedAt,
			&item.OwnerUsername, &item.ClusterKey, &item.VMID, &item.VMName, &item.Node, &item.Managed, &item.QuotaExempt, &item.SyncState,
		); err != nil {
			return nil, err
		}
		item.Payload = rawJSONFromString(payloadRaw)
		if startedAt.Valid {
			value := startedAt.String
			item.StartedAt = &value
		}
		if finishedAt.Valid {
			value := finishedAt.String
			item.FinishedAt = &value
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) loadMaintenanceTasks(ctx context.Context) ([]maintenanceTaskSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, kind, payload_json, status, error, created_at, updated_at, started_at, finished_at
		FROM maintenance_tasks
		ORDER BY id DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]maintenanceTaskSummary, 0)
	for rows.Next() {
		var item maintenanceTaskSummary
		var payloadRaw string
		var startedAt sql.NullString
		var finishedAt sql.NullString
		if err := rows.Scan(&item.ID, &item.Kind, &payloadRaw, &item.Status, &item.Error, &item.CreatedAt, &item.UpdatedAt, &startedAt, &finishedAt); err != nil {
			return nil, err
		}
		item.Payload = rawJSONFromString(payloadRaw)
		if startedAt.Valid {
			value := startedAt.String
			item.StartedAt = &value
		}
		if finishedAt.Valid {
			value := finishedAt.String
			item.FinishedAt = &value
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) loadVMTask(ctx context.Context, vmID, taskID int64) (*vmTaskSummary, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, vm_id, seq, kind, payload_json, status, error, attempt_count, created_at, updated_at, started_at, finished_at
		FROM vm_tasks
		WHERE vm_id = $1 AND id = $2
	`, vmID, taskID)

	var item vmTaskSummary
	var payloadRaw string
	var startedAt sql.NullString
	var finishedAt sql.NullString
	if err := row.Scan(&item.ID, &item.VMID, &item.Seq, &item.Kind, &payloadRaw, &item.Status, &item.Error, &item.AttemptCount, &item.CreatedAt, &item.UpdatedAt, &startedAt, &finishedAt); err != nil {
		return nil, err
	}
	item.Payload = rawJSONFromString(payloadRaw)
	if startedAt.Valid {
		value := startedAt.String
		item.StartedAt = &value
	}
	if finishedAt.Valid {
		value := finishedAt.String
		item.FinishedAt = &value
	}
	return &item, nil
}

func queueVMTaskTx(ctx context.Context, tx *sql.Tx, vmID int64, kind string, payload any) error {
	if err := lockVMForTask(ctx, tx, vmID); err != nil {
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
	payloadJSON := mustJSON(payload)
	now := timestamp()
	_, err := tx.ExecContext(ctx, `
		INSERT INTO vm_tasks(vm_id, seq, kind, payload_json, status, created_at, updated_at)
		VALUES($1,$2,$3,$4, 'pending', $5, $6)
	`, vmID, nextSeq, kind, payloadJSON, now, now)
	return err
}

func lockVMForTask(ctx context.Context, q vmRowQuerier, vmID int64) error {
	var lockedID int64
	return q.QueryRowContext(ctx, `SELECT id FROM vms WHERE id = $1 FOR UPDATE`, vmID).Scan(&lockedID)
}

func cancelVMTasksTx(ctx context.Context, tx *sql.Tx, vmID int64) error {
	now := timestamp()
	_, err := tx.ExecContext(ctx, `
		UPDATE vm_tasks
		SET status = 'canceled', updated_at = $1, finished_at = COALESCE(finished_at, $2)
		WHERE vm_id = $3
		  AND status NOT IN ('done', 'canceled')
	`, now, now, vmID)
	return err
}

func normalizeStringList(values []string) []string {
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

func validSecurityGroupName(name string) bool {
	return sgNamePattern.MatchString(name)
}

func validUsernameLike(name string) bool {
	return usernameTokenRegex.MatchString(name)
}

func normalizeCIDR(input string, ethertype string) (string, error) {
	ip := net.ParseIP(input)
	if ip == nil {
		_, n, err := net.ParseCIDR(input)
		if err != nil {
			return "", err
		}
		if ethertype == "ipv4" && n.IP.To4() == nil {
			return "", fmt.Errorf("cidr must be ipv4")
		}
		if ethertype == "ipv6" && n.IP.To4() != nil {
			return "", fmt.Errorf("cidr must be ipv6")
		}
		return n.String(), nil
	}

	if ethertype == "ipv4" {
		return ip.To4().String() + "/32", nil
	}
	if ethertype == "ipv6" {
		return ip.String() + "/128", nil
	}
	return "", fmt.Errorf("unsupported ethertype %q", ethertype)
}

func parsePort(v *int, raw any) error {
	if raw == nil {
		*v = 0
		return nil
	}
	switch n := raw.(type) {
	case float64:
		*v = int(n)
	case int:
		*v = n
	case int64:
		*v = int(n)
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return err
		}
		*v = int(i)
	case string:
		i, err := strconv.Atoi(n)
		if err != nil {
			return err
		}
		*v = i
	default:
		return fmt.Errorf("invalid port type %T", raw)
	}
	return nil
}

func randomPassword(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	if n <= 0 {
		n = 16
	}
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			out[i] = alphabet[i%len(alphabet)]
			continue
		}
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "duplicate key value violates unique constraint")
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Server) currentUser(r *http.Request) (*model.User, error) {
	return s.auth.CurrentUser(r)
}

func (s *Server) currentGroups(r *http.Request) ([]string, *model.User, error) {
	user, err := s.currentUser(r)
	if err != nil {
		return nil, nil, err
	}
	return parseJSONStrings(user.GroupsJSON), user, nil
}

func (s *Server) adminAndUser(r *http.Request) (*model.User, bool, error) {
	user, err := s.currentUser(r)
	if err != nil {
		return nil, false, err
	}
	return user, user.IsAdmin, nil
}

func parseNullableTime(raw sql.NullString) *string {
	if !raw.Valid || raw.String == "" {
		return nil
	}
	value := raw.String
	return &value
}

func parseTimeString(raw string) string {
	return raw
}

func (s *Server) loadUserRow(ctx context.Context, username string) (*model.User, error) {
	return loadUserRowFrom(ctx, s.db, username, false)
}

func loadUserRowForUpdate(ctx context.Context, tx *sql.Tx, username string) (*model.User, error) {
	return loadUserRowFrom(ctx, tx, username, true)
}

func loadUserRowFrom(ctx context.Context, q vmRowQuerier, username string, forUpdate bool) (*model.User, error) {
	var user model.User
	var createdAt, updatedAt string
	var lastLogin sql.NullString
	query := `
		SELECT id, username, email, name, groups_json, is_active, is_admin, created_at, updated_at, last_login_at
		FROM users
		WHERE username = $1
	`
	if forUpdate {
		query += " FOR UPDATE"
	}
	err := q.QueryRowContext(ctx, query, username).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.Name,
		&user.GroupsJSON,
		&user.IsActive,
		&user.IsAdmin,
		&createdAt,
		&updatedAt,
		&lastLogin,
	)
	if err != nil {
		return nil, err
	}
	if t, err := time.Parse(time.RFC3339Nano, createdAt); err == nil {
		user.CreatedAt = t
	}
	if t, err := time.Parse(time.RFC3339Nano, updatedAt); err == nil {
		user.UpdatedAt = t
	}
	if lastLogin.Valid {
		if t, err := time.Parse(time.RFC3339Nano, lastLogin.String); err == nil {
			user.LastLoginAt = &t
		}
	}
	return &user, nil
}

func (s *Server) getClusterConfig(clusterKey string) (config.Cluster, error) {
	cluster, ok := s.config.ClusterByKey(clusterKey)
	if !ok {
		return config.Cluster{}, fmt.Errorf("unknown cluster %q", clusterKey)
	}
	return cluster, nil
}

func (s *Server) effectiveQuota(user *model.User) quota {
	limits := s.config.EffectiveUserLimit(parseJSONStrings(user.GroupsJSON))
	return quota{
		Number:        limits.Number,
		CPU:           limits.CPU,
		Memory:        limits.Memory,
		Storage:       limits.Storage,
		SecurityGroup: limits.SecurityGroup,
		UESTC:         limits.UESTC,
	}
}

type vmUsageQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Server) listUserVMUsage(ctx context.Context, username string) (count, cpu, memory, storage int, err error) {
	return listUserVMUsageFrom(ctx, s.db, username)
}

func listUserVMUsageFrom(ctx context.Context, q vmUsageQuerier, username string) (count, cpu, memory, storage int, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT config_json
		FROM vms
		WHERE owner_username = $1 AND deleted_at IS NULL AND managed = 1 AND quota_exempt = 0
	`, username)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return 0, 0, 0, 0, err
		}
		var cfg map[string]any
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			continue
		}
		count++
		if v, ok := cfg["cpu_cores"]; ok {
			if n, ok := intFromAny(v); ok {
				cpu += n
			}
		}
		if v, ok := cfg["memory_gb"]; ok {
			if n, ok := intFromAny(v); ok {
				memory += n
			}
		}
		if v, ok := cfg["disk_gb"]; ok {
			if n, ok := intFromAny(v); ok {
				storage += n
			}
		}
	}
	return count, cpu, memory, storage, rows.Err()
}

func (s *Server) countUserSecurityGroups(ctx context.Context, username string) (int, error) {
	return countUserSecurityGroupsFrom(ctx, s.db, username)
}

func countUserSecurityGroupsFrom(ctx context.Context, q vmUsageQuerier, username string) (int, error) {
	var count int
	if err := q.QueryRowContext(ctx, `
		SELECT COUNT(1)
		FROM security_groups
		WHERE owner_username = $1
	`, username).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

var (
	errVMQuotaExceeded                 = errors.New("quota exceeded")
	errSecurityGroupQuotaExceeded      = errors.New("security group quota exceeded")
	errSecurityGroupQuotaNotConfigured = errors.New("security group quota not configured")
)

func (s *Server) checkOwnerVMQuotaTx(ctx context.Context, tx *sql.Tx, owner string, cpuCores, memoryGB, diskGB int, previous *vmSummary) error {
	quotaUser, err := loadUserRowForUpdate(ctx, tx, owner)
	if err != nil {
		return err
	}
	count, usedCPU, usedMemory, usedStorage, err := listUserVMUsageFrom(ctx, tx, owner)
	if err != nil {
		return err
	}
	if previous != nil && previous.DeletedAt == nil && previous.Managed && !previous.QuotaExempt && previous.OwnerUsername == owner {
		oldCfg := map[string]any{}
		_ = json.Unmarshal(previous.Config, &oldCfg)
		count--
		usedCPU -= intFromOrZero(oldCfg, "cpu_cores")
		usedMemory -= intFromOrZero(oldCfg, "memory_gb")
		usedStorage -= intFromOrZero(oldCfg, "disk_gb")
	}
	limits := s.effectiveQuota(quotaUser)
	if count+1 > limits.Number || usedCPU+cpuCores > limits.CPU || usedMemory+memoryGB > limits.Memory || usedStorage+diskGB > limits.Storage {
		return errVMQuotaExceeded
	}
	return nil
}

func (s *Server) writeOwnerVMQuotaError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errVMQuotaExceeded):
		s.jsonError(w, http.StatusBadRequest, errVMQuotaExceeded.Error())
	case errors.Is(err, sql.ErrNoRows):
		s.jsonError(w, http.StatusBadRequest, "owner user not found")
	default:
		s.jsonError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) checkSecurityGroupQuotaTx(ctx context.Context, tx *sql.Tx, owner string) error {
	quotaUser, err := loadUserRowForUpdate(ctx, tx, owner)
	if err != nil {
		return err
	}
	limits := s.effectiveQuota(quotaUser)
	if limits.SecurityGroup <= 0 {
		return errSecurityGroupQuotaNotConfigured
	}
	count, err := countUserSecurityGroupsFrom(ctx, tx, owner)
	if err != nil {
		return err
	}
	if count+1 > limits.SecurityGroup {
		return errSecurityGroupQuotaExceeded
	}
	return nil
}

func (s *Server) clusterVMCounts(ctx context.Context, clusterKey string) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(1)
		FROM vms
		WHERE cluster_key = $1 AND deleted_at IS NULL
	`, clusterKey).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

type vmIDQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func nextClusterVMID(ctx context.Context, q vmIDQuerier, clusterKey string, startVMID, limit int) (int, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT vmid
		FROM vms
		WHERE cluster_key = $1 AND deleted_at IS NULL
		ORDER BY vmid
	`, clusterKey)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	used := make(map[int]struct{}, limit)
	for rows.Next() {
		var vmid int
		if err := rows.Scan(&vmid); err != nil {
			return 0, err
		}
		used[vmid] = struct{}{}
	}

	for vmid := startVMID; vmid < startVMID+limit; vmid++ {
		if _, ok := used[vmid]; !ok {
			return vmid, nil
		}
	}
	return 0, fmt.Errorf("no vmid available in cluster %s", clusterKey)
}

func (s *Server) nextClusterVMID(ctx context.Context, clusterKey string, startVMID, limit int) (int, error) {
	return nextClusterVMID(ctx, s.db, clusterKey, startVMID, limit)
}

func (s *Server) deriveIPv4(cluster config.Cluster, bridgeKey string, vmid int) (string, error) {
	bridge, ok := cluster.BridgeByKey(bridgeKey)
	if !ok {
		return "", fmt.Errorf("unknown bridge %q", bridgeKey)
	}
	base, ok := netParseIPv4(bridge.IPv4.StartIP)
	if !ok {
		return "", fmt.Errorf("bridge %s has invalid ipv4 start_ip", bridgeKey)
	}
	offset := vmid - cluster.StartVMID
	ip, err := addIPv4(base, offset)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%d", ip.String(), bridge.IPv4.CIDR), nil
}

type vmAllocationQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Server) choosePlacementNode(ctx context.Context, q vmAllocationQuerier, clusterKey string, cpu config.CPUClass, storage config.StorageClass, requestedCores int, requestedMemoryGB int, templateReal json.RawMessage) (string, error) {
	candidates := normalizeStringList(cpu.Node)
	templateNode := templateNodeFromRealStatus(templateReal)
	if len(candidates) == 0 {
		candidates = normalizeStringList(storage.Node)
		if len(candidates) == 0 {
			return templateNode, nil
		}
	}
	eligible := candidates[:0]
	for _, node := range candidates {
		if storage.AvailableOn(node) {
			eligible = append(eligible, node)
		}
	}
	if len(eligible) == 0 {
		return "", fmt.Errorf("the selected CPU and storage have no common node")
	}
	if len(eligible) == 1 {
		return eligible[0], nil
	}

	best, found, err := s.lowestStaticAllocationNode(ctx, q, clusterKey, eligible, cpu, requestedCores, requestedMemoryGB, templateNode)
	if err != nil {
		return "", err
	}
	if found {
		return best, nil
	}
	if containsString(eligible, templateNode) {
		return templateNode, nil
	}
	return eligible[0], nil
}

func (s *Server) lowestStaticAllocationNode(ctx context.Context, q vmAllocationQuerier, clusterKey string, nodes []string, cpu config.CPUClass, requestedCores int, requestedMemoryGB int, preferredTie string) (string, bool, error) {
	var best nodePlacementCandidate
	found := false
	for _, node := range nodes {
		allocatedCPU, allocatedMem, err := s.nodeStaticAllocation(ctx, q, clusterKey, node)
		if err != nil {
			return "", false, err
		}
		current := nodePlacementCandidate{
			Node:         node,
			AllocatedCPU: allocatedCPU,
			AllocatedMem: allocatedMem,
			RequestedCPU: requestedCores,
			RequestedMem: requestedMemoryGB,
			CPULimit:     cpu.Limit,
			MemoryLimit:  cpu.MemoryLimit,
		}
		if !found || betterStaticAllocationNode(current, best, preferredTie) {
			best = current
			found = true
		}
	}
	return best.Node, found, nil
}

func (s *Server) nodeStaticAllocation(ctx context.Context, q vmAllocationQuerier, clusterKey string, node string) (cpu int, memory int, err error) {
	rows, err := q.QueryContext(ctx, `
		SELECT config_json
		FROM vms
		WHERE cluster_key = $1
		  AND deleted_at IS NULL
		  AND managed = 1
		  AND (
		    node = $2
		    OR (COALESCE(node, '') = '' AND target_node = $3)
		  )
	`, clusterKey, node, node)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return 0, 0, err
		}
		var cfg map[string]any
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			continue
		}
		cpu += intFromOrZero(cfg, "cpu_cores")
		memory += intFromOrZero(cfg, "memory_gb")
	}
	return cpu, memory, rows.Err()
}

func betterStaticAllocationNode(current, best nodePlacementCandidate, preferredTie string) bool {
	currentScore := staticAllocationScore(current)
	bestScore := staticAllocationScore(best)
	if currentScore < bestScore-1e-9 {
		return true
	}
	if currentScore > bestScore+1e-9 {
		return false
	}
	if projectedMemRatio(current) < projectedMemRatio(best)-1e-9 {
		return true
	}
	if projectedMemRatio(current) > projectedMemRatio(best)+1e-9 {
		return false
	}
	if projectedCPURatio(current) < projectedCPURatio(best)-1e-9 {
		return true
	}
	if projectedCPURatio(current) > projectedCPURatio(best)+1e-9 {
		return false
	}
	if current.Node == preferredTie && best.Node != preferredTie {
		return true
	}
	if current.Node != preferredTie && best.Node == preferredTie {
		return false
	}
	return current.Node < best.Node
}

func staticAllocationScore(candidate nodePlacementCandidate) float64 {
	return projectedCPURatio(candidate)*nodePlacementCPUWeight + projectedMemRatio(candidate)*nodePlacementMemWeight
}

func projectedCPURatio(candidate nodePlacementCandidate) float64 {
	return resourceRatio(candidate.AllocatedCPU+candidate.RequestedCPU, candidate.CPULimit)
}

func projectedMemRatio(candidate nodePlacementCandidate) float64 {
	return resourceRatio(candidate.AllocatedMem+candidate.RequestedMem, candidate.MemoryLimit)
}

func resourceRatio(value int, limit int) float64 {
	if value <= 0 || limit <= 0 {
		return 0
	}
	return float64(value) / float64(limit)
}

func templateNodeFromRealStatus(raw json.RawMessage) string {
	var real map[string]any
	if err := json.Unmarshal(raw, &real); err != nil {
		return ""
	}
	node, _ := real["node"].(string)
	return strings.TrimSpace(node)
}

const vmBaseSelectColumns = `v.id, v.owner_username, v.cluster_key, v.vmid, v.vmname, v.ip, v.node, v.target_node,
	v.sshkeys_json, v.shared_usernames_json, v.security_group_name, v.uestc_restricted, v.quota_exempt, v.managed,
	v.task_queue_paused, v.config_json, v.prefer_status_json, v.real_status_json, v.sync_state, v.sync_error, v.version,
	v.created_at, v.updated_at, v.deleted_at, v.delete_requested_at, v.delete_execute_after, v.delete_started_at`

type vmScanBuffers struct {
	sshkeys, shared                                                   string
	configRaw, preferRaw, realRaw                                     string
	node, targetNode                                                  sql.NullString
	deletedAt, deleteRequestedAt, deleteExecuteAfter, deleteStartedAt sql.NullString
}

func (item *vmSummary) baseScanDest(buf *vmScanBuffers) []any {
	return []any{
		&item.ID,
		&item.OwnerUsername,
		&item.ClusterKey,
		&item.VMID,
		&item.VMName,
		&item.IP,
		&buf.node,
		&buf.targetNode,
		&buf.sshkeys,
		&buf.shared,
		&item.SecurityGroupName,
		&item.UESTCRestricted,
		&item.QuotaExempt,
		&item.Managed,
		&item.TaskQueuePaused,
		&buf.configRaw,
		&buf.preferRaw,
		&buf.realRaw,
		&item.SyncState,
		&item.SyncError,
		&item.Version,
		&item.CreatedAt,
		&item.UpdatedAt,
		&buf.deletedAt,
		&buf.deleteRequestedAt,
		&buf.deleteExecuteAfter,
		&buf.deleteStartedAt,
	}
}

func (buf *vmScanBuffers) apply(item *vmSummary) {
	if buf.node.Valid {
		item.Node = buf.node.String
	}
	if buf.targetNode.Valid {
		item.TargetNode = buf.targetNode.String
	}
	item.Config = rawJSONFromString(buf.configRaw)
	item.PreferStatus = rawJSONFromString(buf.preferRaw)
	item.RealStatus = rawJSONFromString(buf.realRaw)
	item.SSHKeys = parseJSONStrings(buf.sshkeys)
	item.SharedUsernames = parseJSONStrings(buf.shared)
	item.DeletedAt = parseNullableTime(buf.deletedAt)
	item.DeleteRequestedAt = parseNullableTime(buf.deleteRequestedAt)
	item.DeleteStartedAt = parseNullableTime(buf.deleteStartedAt)
	item.DeleteExecuteAfter = parseNullableTime(buf.deleteExecuteAfter)
}

func (s *Server) loadVMRow(ctx context.Context, id int64) (*vmSummary, error) {
	return loadVMRow(ctx, s.db, id)
}

type vmRowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadVMRow(ctx context.Context, q vmRowQuerier, id int64) (*vmSummary, error) {
	return loadVMRowWithLock(ctx, q, id, false)
}

func loadVMRowForUpdate(ctx context.Context, q vmRowQuerier, id int64) (*vmSummary, error) {
	return loadVMRowWithLock(ctx, q, id, true)
}

func loadVMRowWithLock(ctx context.Context, q vmRowQuerier, id int64, forUpdate bool) (*vmSummary, error) {
	query := `SELECT ` + vmBaseSelectColumns + `, v.password, v.metrics_json
		FROM vms v
		WHERE v.id = $1`
	if forUpdate {
		query += " AND v.deleted_at IS NULL FOR UPDATE"
	}
	row := q.QueryRowContext(ctx, query, id)

	var item vmSummary
	var buf vmScanBuffers
	var metricsRaw string
	dest := append(item.baseScanDest(&buf), &item.Password, &metricsRaw)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	buf.apply(&item)
	item.MetricsHistory = parseVMMetricPoints(metricsRaw)
	return &item, nil
}

func (s *Server) loadVMMeta(ctx context.Context, id int64) (*vmSummary, error) {
	return loadVMMeta(ctx, s.db, id)
}

func loadVMMeta(ctx context.Context, q vmRowQuerier, id int64) (*vmSummary, error) {
	row := q.QueryRowContext(ctx, `SELECT `+vmBaseSelectColumns+`
		FROM vms v
		WHERE v.id = $1`, id)

	var item vmSummary
	var buf vmScanBuffers
	if err := row.Scan(item.baseScanDest(&buf)...); err != nil {
		return nil, err
	}
	buf.apply(&item)
	return &item, nil
}

func (s *Server) loadVMMetricsAndPassword(ctx context.Context, id int64, includePassword bool) (string, []vmMetricPoint, error) {
	var password, metricsRaw string
	if includePassword {
		if err := s.db.QueryRowContext(ctx, `SELECT password, metrics_json FROM vms WHERE id = $1`, id).Scan(&password, &metricsRaw); err != nil {
			return "", nil, err
		}
	} else if err := s.db.QueryRowContext(ctx, `SELECT metrics_json FROM vms WHERE id = $1`, id).Scan(&metricsRaw); err != nil {
		return "", nil, err
	}
	return password, parseVMMetricPoints(metricsRaw), nil
}

func (s *Server) visibleVM(ctx context.Context, id int64, user *model.User) (*vmSummary, error) {
	item, err := s.loadVMRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if user.IsAdmin || user.Username == item.OwnerUsername {
		return item, nil
	}
	if containsString(item.SharedUsernames, user.Username) {
		return item, nil
	}
	return nil, sql.ErrNoRows
}

func (s *Server) loadSecurityGroupRow(ctx context.Context, owner, name string) (*securityGroupSummary, error) {
	return loadSecurityGroupRowFrom(ctx, s.db, owner, name)
}

func loadSecurityGroupRowFrom(ctx context.Context, q vmRowQuerier, owner, name string) (*securityGroupSummary, error) {
	row := q.QueryRowContext(ctx, `
		SELECT id, owner_username, name, rules_json, policy_in, policy_out, created_at, updated_at
		FROM security_groups
		WHERE owner_username = $1 AND name = $2
	`, owner, name)

	var item securityGroupSummary
	var rulesRaw string
	if err := row.Scan(&item.ID, &item.OwnerUsername, &item.Name, &rulesRaw, &item.PolicyIn, &item.PolicyOut, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	item.PolicyIn = normalizeFirewallPolicyDisplay(item.PolicyIn)
	item.PolicyOut = normalizeFirewallPolicyDisplay(item.PolicyOut)
	item.Rules = rawJSONFromString(rulesRaw)
	return &item, nil
}

func (s *Server) loadTemplateRow(ctx context.Context, clusterKey string, templateVMID int) (*templateSummary, error) {
	return loadTemplateRowFrom(ctx, s.db, clusterKey, templateVMID)
}

func loadTemplateRowFrom(ctx context.Context, q vmRowQuerier, clusterKey string, templateVMID int) (*templateSummary, error) {
	row := q.QueryRowContext(ctx, `
		SELECT id, cluster_key, template_vmid, name, description, os_type, real_status_json, last_seen_at, created_at, updated_at
		FROM templates
		WHERE cluster_key = $1 AND template_vmid = $2
	`, clusterKey, templateVMID)

	var item templateSummary
	var realRaw string
	if err := row.Scan(
		&item.ID,
		&item.ClusterKey,
		&item.TemplateVMID,
		&item.Name,
		&item.Description,
		&item.OSType,
		&realRaw,
		&item.LastSeenAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	item.RealStatus = rawJSONFromString(realRaw)
	return &item, nil
}

func (s *Server) loadSSHKeyRow(ctx context.Context, ownerUsername string, id int64) (*sshKeySummary, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, owner_username, name, public_key, created_at, updated_at
		FROM ssh_keys
		WHERE owner_username = $1 AND id = $2
	`, ownerUsername, id)

	var item sshKeySummary
	if err := row.Scan(&item.ID, &item.OwnerUsername, &item.Name, &item.PublicKey, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Server) loadSSHKeyRows(ctx context.Context, ownerUsername string) ([]sshKeySummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, owner_username, name, public_key, created_at, updated_at
		FROM ssh_keys
		WHERE owner_username = $1
		ORDER BY name, id
	`, ownerUsername)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]sshKeySummary, 0)
	for rows.Next() {
		var item sshKeySummary
		if err := rows.Scan(&item.ID, &item.OwnerUsername, &item.Name, &item.PublicKey, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) loadSSHKeysByIDs(ctx context.Context, ownerUsername string, ids []int64) ([]string, error) {
	return loadSSHKeysByIDsFrom(ctx, s.db, ownerUsername, ids)
}

func loadSSHKeysByIDsFrom(ctx context.Context, q vmRowQuerier, ownerUsername string, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		var publicKey, name string
		if err := q.QueryRowContext(ctx, `
			SELECT public_key, name
			FROM ssh_keys
			WHERE owner_username = $1 AND id = $2
		`, ownerUsername, id).Scan(&publicKey, &name); err != nil {
			return nil, err
		}
		keys = append(keys, annotateSSHKeyLine(publicKey, name, ownerUsername))
	}
	return normalizeSSHKeyList(keys)
}

func (s *Server) loadSSHKeysByIDsAny(ctx context.Context, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		item, err := s.loadSSHKeyRowAny(ctx, id)
		if err != nil {
			return nil, err
		}
		keys = append(keys, annotateSSHKeyLine(item.PublicKey, item.Name, item.OwnerUsername))
	}
	return normalizeSSHKeyList(keys)
}

func annotateSSHKeyLine(publicKey, name, ownerUsername string) string {
	publicKey = strings.TrimSpace(strings.ReplaceAll(publicKey, "\r", ""))
	if publicKey == "" {
		return ""
	}
	label := strings.TrimSpace(name)
	if ownerUsername != "" {
		if label != "" {
			label += "@"
		}
		label += ownerUsername
	}
	if label == "" {
		return publicKey
	}
	return publicKey + " " + label
}

func (s *Server) loadSSHKeyRowAny(ctx context.Context, id int64) (*sshKeySummary, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, owner_username, name, public_key, created_at, updated_at
		FROM ssh_keys
		WHERE id = $1
	`, id)

	var item sshKeySummary
	if err := row.Scan(&item.ID, &item.OwnerUsername, &item.Name, &item.PublicKey, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Server) visibleSecurityGroup(ctx context.Context, ownerUsername, name string, current *model.User) (*securityGroupSummary, error) {
	item, err := s.loadSecurityGroupRow(ctx, ownerUsername, name)
	if err != nil {
		return nil, err
	}
	if current.IsAdmin || current.Username == ownerUsername {
		return item, nil
	}
	return nil, sql.ErrNoRows
}

func (s *Server) listVMsForUser(ctx context.Context, current *model.User) ([]vmSummary, error) {
	return s.listVMs(ctx, current, false)
}

func (s *Server) listAllVMs(ctx context.Context) ([]vmSummary, error) {
	return s.listVMs(ctx, nil, true)
}

func (s *Server) listVMs(ctx context.Context, current *model.User, includeAll bool) ([]vmSummary, error) {
	where := `v.deleted_at IS NULL`
	args := make([]any, 0, 1)
	if !includeAll {
		if current == nil || current.Username == "" {
			return []vmSummary{}, nil
		}
		where += ` AND v.managed = 1
			AND (v.owner_username = $1
				OR CASE
					WHEN v.shared_usernames_json IS NULL OR btrim(v.shared_usernames_json, E' \t\r\n') IN ('', 'null') THEN false
					WHEN jsonb_typeof(v.shared_usernames_json::jsonb) <> 'array' THEN false
					WHEN EXISTS (
						SELECT 1
						FROM jsonb_array_elements(v.shared_usernames_json::jsonb) AS shared_username(value)
						WHERE jsonb_typeof(shared_username.value) NOT IN ('string', 'null')
					) THEN false
					ELSE v.shared_usernames_json::jsonb @> jsonb_build_array($1::text)
				END)`
		args = append(args, current.Username)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+vmBaseSelectColumns+`,
		       COALESCE(v.metrics_samples, m.samples) AS samples,
		       COALESCE(v.metrics_cpu, m.cpu_sum) AS cpu,
		       COALESCE(v.metrics_memory, m.memory_sum) AS memory,
		       COALESCE(v.metrics_disk_io, m.disk_io_sum) AS disk_io,
		       COALESCE(v.metrics_network, m.network_sum) AS network,
		       v.metrics_samples IS NOT NULL AS has_stored_metrics
		FROM vms v
		LEFT JOIN LATERAL (
			SELECT count(*)::int AS samples,
			       sum(p.cpu) AS cpu_sum,
			       sum(p.memory) AS memory_sum,
			       sum(p.disk_io) AS disk_io_sum,
			       sum(p.network) AS network_sum
			FROM json_to_recordset(
				CASE
					-- The outer join condition alone does not prevent this set function
					-- from reading metrics_json when a stored summary is available.
					WHEN v.metrics_samples IS NOT NULL THEN '[]'::json
					WHEN v.metrics_json IS NULL THEN '[]'::json
					WHEN left(v.metrics_json, 1) = '[' THEN v.metrics_json::json
					WHEN btrim(v.metrics_json, E' \t\r\n') IN ('', 'null') THEN '[]'::json
					ELSE v.metrics_json::json
				END
			) AS p(cpu double precision, memory double precision, disk_io double precision, network double precision)
		) m ON v.metrics_samples IS NULL
		WHERE `+where+`
		ORDER BY v.cluster_key, v.vmid
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]vmSummary, 0)
	for rows.Next() {
		var item vmSummary
		var buf vmScanBuffers
		var samples sql.NullInt64
		var cpuValue, memoryValue, diskIOValue, networkValue sql.NullFloat64
		var hasStoredMetrics bool
		dest := append(item.baseScanDest(&buf), &samples, &cpuValue, &memoryValue, &diskIOValue, &networkValue, &hasStoredMetrics)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		buf.apply(&item)
		if hasStoredMetrics {
			item.Metrics = vmMetricsFromStored(samples, cpuValue, memoryValue, diskIOValue, networkValue)
		} else {
			item.Metrics = vmMetricsFromAggregate(samples, cpuValue, memoryValue, diskIOValue, networkValue)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func vmMetricsFromStored(samples sql.NullInt64, cpu, memory, diskIO, network sql.NullFloat64) *vmMetrics {
	if !samples.Valid || samples.Int64 <= 0 {
		return nil
	}
	return &vmMetrics{
		WindowSeconds: vmMetricsWindowSeconds,
		Samples:       int(samples.Int64),
		CPU:           cpu.Float64,
		Memory:        memory.Float64,
		DiskIO:        diskIO.Float64,
		Network:       network.Float64,
	}
}

func vmMetricsFromAggregate(samples sql.NullInt64, cpuSum, memorySum, diskIOSum, networkSum sql.NullFloat64) *vmMetrics {
	if !samples.Valid || samples.Int64 <= 0 {
		return nil
	}
	count := float64(samples.Int64)
	return &vmMetrics{
		WindowSeconds: vmMetricsWindowSeconds,
		Samples:       int(samples.Int64),
		CPU:           cpuSum.Float64 / count,
		Memory:        memorySum.Float64 / count,
		DiskIO:        diskIOSum.Float64 / count,
		Network:       networkSum.Float64 / count,
	}
}

func (vm *vmSummary) SharedUsernamesToJSON() string {
	if len(vm.SharedUsernames) == 0 {
		return "[]"
	}
	return mustJSON(vm.SharedUsernames)
}

func (s *Server) vmVisibleToCurrentUser(vm *vmSummary, current *model.User) bool {
	return current.IsAdmin || current.Username == vm.OwnerUsername || containsString(vm.SharedUsernames, current.Username)
}

func (s *Server) vmConsoleURL(vm *vmSummary) string {
	if vm == nil {
		return ""
	}
	token, ok := s.config.Tokens.Cluster[vm.ClusterKey]
	if !ok {
		return ""
	}
	site := strings.TrimSpace(token.Site)
	if site == "" {
		return ""
	}
	ref := url.PathEscape(fmt.Sprintf("qemu/%d", vm.VMID))
	return fmt.Sprintf("%s/#v1:0:=%s:4::::30:8::", strings.TrimRight(site, "/"), ref)
}

func parseVMMetricPoints(raw string) []vmMetricPoint {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var points []vmMetricPoint
	if err := json.Unmarshal([]byte(raw), &points); err != nil {
		return nil
	}
	return points
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func validResourceLimits(cluster config.Cluster, cpuKey, storageKey string, cores, memory, disk int) bool {
	cpu, hasCPU := cluster.CPUByKey(cpuKey)
	storage, hasStorage := cluster.StorageByKey(storageKey)
	return hasCPU && hasStorage && cores > 0 && cores <= cpu.Limit && memory > 0 && memory <= cpu.MemoryLimit && disk > 0 && disk <= storage.Limit
}
