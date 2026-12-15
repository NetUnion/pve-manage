package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRestoreDeletionBarrier(t *testing.T) {
	f := newContractFixture(t)
	id := f.ids[contractAliceEmpty]
	request := func(method, path string, code int) {
		t.Helper()
		r := httptest.NewRequest(method, fmt.Sprintf("/api/vms/%d%s", id, path), nil)
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(f.cookie("alice"))
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, r)
		if rec.Code != code {
			t.Fatalf("%s%s: got %d wanted %d: %s", method, path, rec.Code, code, rec.Body.String())
		}
	}
	request(http.MethodDelete, "", 202)
	request(http.MethodPost, "/restore", 200)
	request(http.MethodDelete, "", 202)
	request(http.MethodPost, "/delete-now", 202)
	if _, err := f.db.Exec("UPDATE vms SET delete_started_at=updated_at WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, "/restore", 409)
	request(http.MethodPost, "/delete-now", 409)
	var taskID int64
	if err := f.db.QueryRow(`UPDATE vm_tasks SET status='failed' WHERE id=(SELECT max(id) FROM vm_tasks WHERE vm_id=$1 AND kind='delete') RETURNING id`, id).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, fmt.Sprintf("/tasks/%d/retry", taskID), 200)
	request(http.MethodPost, "/restore", 409)
	var protected bool
	if err := f.db.QueryRow(`SELECT t.status='pending' AND v.delete_started_at IS NOT NULL FROM vm_tasks t JOIN vms v ON v.id=t.vm_id WHERE t.id=$1`, taskID).Scan(&protected); err != nil || !protected {
		t.Fatal("manual retry lost barrier", err)
	}
}
