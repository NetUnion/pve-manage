package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"

	"github.com/NetUnion/pve-manage/internal/model"

	"github.com/go-chi/chi/v5"
)

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	_, err := s.currentUser(r)
	if err != nil {
		s.jsonError(w, http.StatusUnauthorized, err.Error())
		return
	}
	clusterKey := r.URL.Query().Get("cluster_key")
	query := `
		SELECT id, cluster_key, template_vmid, name, description, os_type, real_status_json, last_seen_at, created_at, updated_at
		FROM templates
	`
	args := make([]any, 0)
	if clusterKey != "" {
		query += " WHERE cluster_key = $1"
		args = append(args, clusterKey)
	}
	query += " ORDER BY cluster_key, template_vmid"
	rows, err := s.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	items := make([]templateSummary, 0)
	for rows.Next() {
		var item templateSummary
		var realRaw string
		if err := rows.Scan(&item.ID, &item.ClusterKey, &item.TemplateVMID, &item.Name, &item.Description, &item.OSType, &realRaw, &item.LastSeenAt, &item.CreatedAt, &item.UpdatedAt); err != nil {
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		item.RealStatus = rawJSONFromString(realRaw)
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminListVMs(w http.ResponseWriter, r *http.Request) {
	_, err := s.requireAdmin(r)
	if err != nil {
		s.jsonError(w, http.StatusForbidden, err.Error())
		return
	}
	items, err := s.listAllVMs(r.Context())
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, err := s.requireAdmin(r); err != nil {
		s.jsonError(w, http.StatusForbidden, err.Error())
		return
	}
	userRows, err := s.db.QueryContext(r.Context(), `
		SELECT id, username, email, name, groups_json, is_active, is_admin, created_at, updated_at, last_login_at
		FROM users
		ORDER BY username
	`)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer userRows.Close()

	type adminUserRow struct {
		user  model.User
		quota quotaEnvelope
		usage usageEnvelope
	}
	users := make([]adminUserRow, 0)

	for userRows.Next() {
		var user model.User
		if err := userRows.Scan(&user.ID, &user.Username, &user.Email, &user.Name, &user.GroupsJSON, &user.IsActive, &user.IsAdmin, new(string), new(string), new(sql.NullString)); err != nil {
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		users = append(users, adminUserRow{user: user})
	}
	if err := userRows.Err(); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type usageTotals struct {
		count   int
		cpu     int
		memory  int
		storage int
	}
	usageByUser := make(map[string]usageTotals)
	usageRows, err := s.db.QueryContext(r.Context(), `
		SELECT owner_username, config_json
		FROM vms
		WHERE deleted_at IS NULL AND managed = 1 AND quota_exempt = 0
	`)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for usageRows.Next() {
		var owner string
		var raw string
		if err := usageRows.Scan(&owner, &raw); err != nil {
			_ = usageRows.Close()
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		entry := usageByUser[owner]
		entry.count++
		var cfg map[string]any
		if err := json.Unmarshal([]byte(raw), &cfg); err == nil {
			if v, ok := cfg["cpu_cores"]; ok {
				if n, ok := intFromAny(v); ok {
					entry.cpu += n
				}
			}
			if v, ok := cfg["memory_gb"]; ok {
				if n, ok := intFromAny(v); ok {
					entry.memory += n
				}
			}
			if v, ok := cfg["disk_gb"]; ok {
				if n, ok := intFromAny(v); ok {
					entry.storage += n
				}
			}
		}
		usageByUser[owner] = entry
	}
	if err := usageRows.Err(); err != nil {
		_ = usageRows.Close()
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = usageRows.Close()

	sgByUser := make(map[string]int)
	sgRows, err := s.db.QueryContext(r.Context(), `
		SELECT owner_username, COUNT(1)
		FROM security_groups
		GROUP BY owner_username
	`)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for sgRows.Next() {
		var owner string
		var count int
		if err := sgRows.Scan(&owner, &count); err != nil {
			_ = sgRows.Close()
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		sgByUser[owner] = count
	}
	if err := sgRows.Err(); err != nil {
		_ = sgRows.Close()
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = sgRows.Close()

	items := make([]userEnvelope, 0, len(users))
	for _, row := range users {
		quota := s.effectiveQuota(&row.user)
		usage := usageByUser[row.user.Username]
		items = append(items, userEnvelope{
			Username: row.user.Username,
			Email:    row.user.Email,
			Name:     row.user.Name,
			Groups:   parseJSONStrings(row.user.GroupsJSON),
			IsAdmin:  row.user.IsAdmin,
			Quota: quotaEnvelope{
				Number:        quota.Number,
				CPU:           quota.CPU,
				Memory:        quota.Memory,
				Storage:       quota.Storage,
				SecurityGroup: quota.SecurityGroup,
				UESTC:         quota.UESTC,
			},
			Usage: usageEnvelope{
				Count:         usage.count,
				CPU:           usage.cpu,
				Memory:        usage.memory,
				Storage:       usage.storage,
				SecurityGroup: sgByUser[row.user.Username],
			},
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminListSecurityGroups(w http.ResponseWriter, r *http.Request) {
	if _, err := s.requireAdmin(r); err != nil {
		s.jsonError(w, http.StatusForbidden, err.Error())
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT id, owner_username, name, rules_json, policy_in, policy_out, created_at, updated_at
		FROM security_groups
		ORDER BY owner_username, name
	`)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	items := make([]securityGroupSummary, 0)
	for rows.Next() {
		var item securityGroupSummary
		var rulesRaw string
		if err := rows.Scan(&item.ID, &item.OwnerUsername, &item.Name, &rulesRaw, &item.PolicyIn, &item.PolicyOut, &item.CreatedAt, &item.UpdatedAt); err != nil {
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		item.PolicyIn = normalizeFirewallPolicyDisplay(item.PolicyIn)
		item.PolicyOut = normalizeFirewallPolicyDisplay(item.PolicyOut)
		item.Rules = rawJSONFromString(rulesRaw)
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminListSSHKeys(w http.ResponseWriter, r *http.Request) {
	if _, err := s.requireAdmin(r); err != nil {
		s.jsonError(w, http.StatusForbidden, err.Error())
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT id, owner_username, name, public_key, created_at, updated_at
		FROM ssh_keys
		ORDER BY owner_username, name, id
	`)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	items := make([]sshKeySummary, 0)
	for rows.Next() {
		var item sshKeySummary
		if err := rows.Scan(&item.ID, &item.OwnerUsername, &item.Name, &item.PublicKey, &item.CreatedAt, &item.UpdatedAt); err != nil {
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type adminPatchVMRequest struct {
	IP string `json:"ip"`
}

type adminQuotaExemptPatchRequest struct {
	QuotaExempt *bool `json:"quota_exempt"`
}

func (s *Server) handleAdminPatchVM(w http.ResponseWriter, r *http.Request) {
	current, err := s.requireAdmin(r)
	if err != nil {
		s.jsonError(w, http.StatusForbidden, err.Error())
		return
	}
	_ = current
	id, err := parseIDParam(r, "id")
	if err != nil {
		s.jsonError(w, http.StatusBadRequest, "invalid vm id")
		return
	}
	vm, err := s.loadVMRow(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.jsonError(w, http.StatusNotFound, "vm not found")
			return
		}
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !vm.Managed {
		s.jsonError(w, http.StatusBadRequest, "unmanaged vm ip cannot be modified")
		return
	}
	if vm.SyncState == "deleting" || vm.DeleteRequestedAt != nil {
		s.jsonError(w, http.StatusBadRequest, "vm is pending deletion")
		return
	}
	var req adminPatchVMRequest
	if err := decodeJSONBody(r, &req); err != nil {
		s.jsonError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.IP == "" {
		s.jsonError(w, http.StatusBadRequest, "ip is required")
		return
	}
	cluster, err := s.getClusterConfig(vm.ClusterKey)
	if err != nil {
		s.jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	bridge, ok := cluster.BridgeByKey("custom")
	if !ok {
		for _, candidate := range cluster.Network.Bridge {
			bridge = candidate
			ok = true
			break
		}
	}
	if !ok {
		s.jsonError(w, http.StatusBadRequest, "cluster has no bridge")
		return
	}
	if _, _, err := net.ParseCIDR(req.IP); err != nil {
		s.jsonError(w, http.StatusBadRequest, "invalid cidr")
		return
	}
	var conflict int
	if err := s.db.QueryRowContext(r.Context(), `
		SELECT COUNT(1)
		FROM vms
		WHERE cluster_key = $1 AND ip = $2 AND id != $3 AND deleted_at IS NULL
	`, vm.ClusterKey, req.IP, vm.ID).Scan(&conflict); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if conflict > 0 {
		s.jsonError(w, http.StatusBadRequest, "ip already used")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()
	vm, err = loadVMRowForUpdate(r.Context(), tx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.jsonError(w, http.StatusNotFound, "vm not found")
			return
		}
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !vm.Managed {
		s.jsonError(w, http.StatusBadRequest, "unmanaged vm ip cannot be modified")
		return
	}
	if vm.SyncState == "deleting" || vm.DeleteRequestedAt != nil {
		s.jsonError(w, http.StatusBadRequest, "vm is pending deletion")
		return
	}
	now := timestamp()
	cfg := map[string]any{}
	_ = json.Unmarshal(vm.Config, &cfg)
	cfg["ip"] = req.IP
	cfg["gateway"] = bridge.IPv4.Gateway
	cfgBytes, _ := json.Marshal(cfg)
	prefer := map[string]any{}
	_ = json.Unmarshal(vm.PreferStatus, &prefer)
	prefer["ip"] = req.IP
	prefer["gateway"] = bridge.IPv4.Gateway
	prefer["generation"] = intFromOrZero(prefer, "generation") + 1
	preferBytes, _ := json.Marshal(prefer)
	currentPower := vmPowerFromRaw(vm.RealStatus)
	if currentPower == "" {
		currentPower = "unknown"
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE vms
		SET ip = $1, config_json = $2, prefer_status_json = $3, sync_state = 'pending', sync_error = NULL, updated_at = $4, version = version + 1
		WHERE id = $5
	`, req.IP, string(cfgBytes), string(preferBytes), now, vm.ID); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := queueVMTaskTx(r.Context(), tx, vm.ID, "apply", map[string]any{"vm_id": vm.ID, "reason": "admin_ip"}); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if currentPower == "running" {
		if err := queueVMTaskTx(r.Context(), tx, vm.ID, "reboot", map[string]any{"vm_id": vm.ID, "reason": "admin_ip"}); err != nil {
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "queued": true})
}

func (s *Server) handleAdminSetQuotaExempt(w http.ResponseWriter, r *http.Request) {
	if _, err := s.requireAdmin(r); err != nil {
		s.jsonError(w, http.StatusForbidden, err.Error())
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		s.jsonError(w, http.StatusBadRequest, "invalid vm id")
		return
	}
	var req adminQuotaExemptPatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		s.jsonError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.QuotaExempt == nil {
		s.jsonError(w, http.StatusBadRequest, "quota_exempt is required")
		return
	}
	exempt := *req.QuotaExempt
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback() }()
	vm, err := loadVMRowForUpdate(r.Context(), tx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.jsonError(w, http.StatusNotFound, "vm not found")
			return
		}
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if vm.SyncState == "deleting" || vm.DeleteRequestedAt != nil {
		s.jsonError(w, http.StatusBadRequest, "vm is pending deletion")
		return
	}
	if vm.QuotaExempt == exempt {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "quota_exempt": vm.QuotaExempt})
		return
	}
	cfg := map[string]any{}
	_ = json.Unmarshal(vm.Config, &cfg)
	if vm.Managed && !exempt {
		if err := s.checkOwnerVMQuotaTx(r.Context(), tx, vm.OwnerUsername, intFromOrZero(cfg, "cpu_cores"), intFromOrZero(cfg, "memory_gb"), intFromOrZero(cfg, "disk_gb"), vm); err != nil {
			s.writeOwnerVMQuotaError(w, err)
			return
		}

		cluster, err := s.getClusterConfig(vm.ClusterKey)
		if err != nil || !validResourceLimits(cluster, stringFromMap(cfg, "cpu_key"), stringFromMap(cfg, "storage_key"), intFromOrZero(cfg, "cpu_cores"), intFromOrZero(cfg, "memory_gb"), intFromOrZero(cfg, "disk_gb")) {
			s.jsonError(w, 400, "invalid or excessive cluster resources")
			return
		}
	}
	prefer := map[string]any{}
	_ = json.Unmarshal(vm.PreferStatus, &prefer)
	cfg["quota_exempt"] = exempt
	prefer["quota_exempt"] = exempt
	prefer["generation"] = intFromOrZero(prefer, "generation") + 1
	cfgBytes, _ := json.Marshal(cfg)
	preferBytes, _ := json.Marshal(prefer)
	now := timestamp()
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE vms
		SET quota_exempt = $1, config_json = $2, prefer_status_json = $3, sync_state = CASE WHEN managed = 1 THEN 'pending' ELSE sync_state END,
		    sync_error = NULL, updated_at = $4, version = version + 1
		WHERE id = $5
	`, boolToInt(exempt), string(cfgBytes), string(preferBytes), now, vm.ID); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if vm.Managed {
		if err := queueVMTaskTx(r.Context(), tx, vm.ID, "apply", map[string]any{"vm_id": vm.ID, "quota_exempt": exempt}); err != nil {
			s.jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	vm, err = s.loadVMRow(r.Context(), vm.ID)
	if err != nil {
		s.jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, vm)
}

func parseIDParam(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, name), 10, 64)
}
