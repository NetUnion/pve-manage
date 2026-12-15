package pgtest

import "testing"

func TestDSNGuard(t *testing.T) {
	const local = "postgres://postgres@127.0.0.1:5432/pve_manage_test_admin"
	if _, err := validateDSN(local, "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := validateDSN(local, ""); err == nil {
		t.Fatal("missing confirmation")
	}
	for _, dsn := range []string{"postgres://db.example:5432/pve_manage_test_admin", "postgres://127.0.0.1:5432/postgres", local + "?host=remote", local + "?service=production", local + "?dbname=other"} {
		if _, err := validateDSN(dsn, "1"); err == nil {
			t.Fatal("unsafe DSN accepted")
		}
	}
}
