package worker

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"time"
)

// A QueryRow on a pinned pgx connection is busy until Scan has consumed
// the result. Serialize that whole interval with writes and heartbeat probes.
// Neither queue holds this mutex while talking to PVE.
type leaderSession struct {
	conn *sql.Conn
	mu   sync.Mutex
}

func (s *leaderSession) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.ExecContext(ctx, query, args...)
}

func (s *leaderSession) ping(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.PingContext(ctx)
}

type controlSession interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (w *Worker) control() controlSession {
	if w.leader != nil {
		return w.leader
	}
	return w.db
}

// Keep a dedicated PostgreSQL session for the lifetime of the single active
// worker. Closing a sql.Conn normally returns its session (and locks) to the
// pool, so discard this connection instead.
func (w *Worker) acquireLeadership(ctx context.Context) (*leaderSession, error) {
	conn, err := w.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	session := &leaderSession{conn: conn}
	var acquired bool
	if err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(18276, 1)").Scan(&acquired); err != nil {
		discardLeader(session)
		return nil, err
	}
	if !acquired {
		conn.Close()
		return nil, errors.New("another worker is active")
	}
	return session, nil
}

func discardLeader(session *leaderSession) {
	conn := session.conn
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close()
}

func monitorLeader(ctx context.Context, conn *leaderSession, cancel context.CancelFunc, done chan struct{}) {
	defer close(done)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			probe, stop := context.WithTimeout(ctx, 3*time.Second)
			err := conn.ping(probe)
			stop()
			if err != nil {
				cancel()
				return
			}
		}
	}
}

var errTaskChanged = errors.New("task no longer eligible")

func requireUpdate(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errTaskChanged
	}
	return nil
}

// Match both the VM revision and the actual running task. In particular, an
// old apply task must not acquire a new deletion after restore + delete.
const deletionMatch = `
 WHERE id=$1 AND version=$2 AND delete_requested_at=$3 AND deleted_at IS NULL
 AND EXISTS (SELECT 1 FROM vm_tasks WHERE id=$4 AND vm_id=vms.id AND status='running')`

func (w *Worker) beginCleanup(ctx context.Context, vm vmRow, taskID int64) error {
	return requireUpdate(w.control().ExecContext(ctx, `UPDATE vms SET delete_started_at=COALESCE(delete_started_at,$5)`+deletionMatch, vm.ID, vm.Version, vm.DeleteRequestedAt.String, taskID, timestamp()))
}
func (w *Worker) checkDeletion(ctx context.Context, vm vmRow, taskID int64, started bool) error {
	var ok bool
	queryRow := w.db.QueryRowContext
	if w.leader != nil {
		w.leader.mu.Lock()
		defer w.leader.mu.Unlock()
		queryRow = w.leader.conn.QueryRowContext
	}
	err := queryRow(ctx, `SELECT EXISTS(SELECT 1 FROM vms`+deletionMatch+` AND (NOT $5 OR delete_started_at IS NOT NULL))`, vm.ID, vm.Version, vm.DeleteRequestedAt.String, taskID, started).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errTaskChanged
	}
	return nil
}
