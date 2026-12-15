package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPowerRetryKeyAndQueueCoalescing(t *testing.T) {
	f := newContractFixture(t)
	id := f.ids[contractAliceEmpty]
	send := func(action, key string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/vms/%d/power", id), strings.NewReader(fmt.Sprintf(`{"power":%q}`, action)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(f.cookie("alice"))
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%d expected %d: %s", rec.Code, want, rec.Body.String())
		}
	}
	send("reboot", "first", 200)
	send("reboot", "first", 409)
	send("reboot", "", 200)
	if _, err := f.db.Exec("UPDATE vm_tasks SET status='done' WHERE vm_id=$1 AND kind='power'", id); err != nil {
		t.Fatal(err)
	}
	send("reboot", "first", 409)
	send("stopped", "second", 200)
	send("running", "start", 200)
	send("reboot", "third", 200)
	var desired string
	if err := f.db.QueryRow("SELECT prefer_status_json::jsonb->>'power' FROM vms WHERE id=$1", id).Scan(&desired); err != nil || desired != "running" {
		t.Fatalf("desired power after reboot: %q, %v", desired, err)
	}
	var n int
	if err := f.db.QueryRow("SELECT count(*) FROM vm_tasks WHERE vm_id=$1 AND kind='power'", id).Scan(&n); err != nil || n != 4 {
		t.Fatal(err, n)
	}
}
