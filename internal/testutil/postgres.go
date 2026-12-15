package testutil

import (
	"context"
	"database/sql"
	"testing"
	"time"

	dbstore "github.com/NetUnion/pve-manage/internal/db"
	"github.com/NetUnion/pve-manage/internal/testutil/pgtest"
)

// OpenIsolatedPostgreSQL creates a disposable database on the server selected by
// TEST_DATABASE_URL. Tests skip when no local PostgreSQL server is configured.
func OpenIsolatedPostgreSQL(tb testing.TB) *sql.DB {
	tb.Helper()
	database := pgtest.OpenIsolatedPostgreSQL(tb, dbstore.Open)
	migrateCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := dbstore.Migrate(migrateCtx, database); err != nil {
		tb.Fatal(err)
	}
	return database
}
