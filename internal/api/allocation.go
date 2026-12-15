package api

import (
	"database/sql"
	"net/http"
	"net/netip"
	"strings"
)

// Keep the prefix for PVE, but reserve the host independently of the mask.
// The separate SELECT gets a fresh READ COMMITTED snapshot after waiting.
func (s *Server) reserveVMAddress(w http.ResponseWriter, r *http.Request, tx *sql.Tx, cluster string, id int64, ip *string) bool {
	prefix, err := netip.ParsePrefix(strings.TrimSpace(*ip))
	if err != nil || prefix.Addr().Is4In6() {
		s.jsonError(w, 400, "invalid cidr")
		return false
	}
	*ip = prefix.String()
	if _, err = tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "pve-manage:cluster-ip:"+cluster); err != nil {
		s.jsonError(w, 500, "cannot lock address allocation")
		return false
	}
	var conflict bool
	if err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT FROM vms WHERE cluster_key=$1 AND deleted_at IS NULL AND id<>$2 AND vm_ip_host(ip)=$3)`, cluster, id, prefix.Addr().String()).Scan(&conflict); err != nil {
		s.jsonError(w, 500, "cannot verify address")
		return false
	}
	if conflict {
		s.jsonError(w, 409, "ip already used")
		return false
	}
	return true
}

func (s *Server) lockVMGroup(w http.ResponseWriter, r *http.Request, tx *sql.Tx, owner, name string) bool {
	var id int64
	err := tx.QueryRowContext(r.Context(), `SELECT id FROM security_groups WHERE owner_username=$1 AND name=$2 FOR KEY SHARE`, owner, name).Scan(&id)
	if err == sql.ErrNoRows {
		s.jsonError(w, 400, "security group not found for owner")
		return false
	}
	if err != nil {
		s.jsonError(w, 500, "cannot verify security group")
		return false
	}
	return true
}
