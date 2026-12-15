package api

import (
	"database/sql"
	"net/http"
	"strings"
)

// Reserve a client retry key in the same transaction as the mutation. We
// deliberately don't cache responses, which may contain owner-only fields.
func (s *Server) reserveRequest(w http.ResponseWriter, r *http.Request, tx *sql.Tx, username string) bool {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		return true
	}
	if len(key) > 128 {
		s.jsonError(w, 400, "invalid idempotency key")
		return false
	}
	res, err := tx.ExecContext(r.Context(), `INSERT INTO vm_request_keys(username,request_key) VALUES($1,$2)
 ON CONFLICT(username,request_key) DO UPDATE SET created_at=now()
 WHERE vm_request_keys.created_at < now()-interval '24 hours'`, username, key)
	if err != nil {
		s.jsonError(w, 500, "cannot reserve request key")
		return false
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		s.jsonError(w, 409, "request already accepted; refresh before retrying")
		return false
	}
	return true
}
