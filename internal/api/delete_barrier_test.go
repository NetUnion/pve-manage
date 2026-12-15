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
}
