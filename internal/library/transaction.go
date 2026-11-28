package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// sql.Tx becomes unusable after any Commit attempt, including SQLITE_BUSY.
// A dedicated connection keeps SQLite's still-active transaction available for
// a bounded retry when a reader briefly prevents a DELETE-journal commit.
type writeTransaction struct {
	conn   *sql.Conn
	ctx    context.Context
	active bool
}

func sqliteBusy(err error) bool {
	var coded interface{ Code() int }
	return errors.As(err, &coded) && (coded.Code()&255 == 5 || coded.Code()&255 == 6)
}
func beginWrite(ctx context.Context, db *sql.DB) (*writeTransaction, error) {
	conn, e := db.Conn(ctx)
	if e != nil {
		return nil, e
	}
	t := &writeTransaction{conn: conn, ctx: ctx}
	if _, e = conn.ExecContext(ctx, "PRAGMA busy_timeout=1000; PRAGMA cache_size=-8192; PRAGMA cache_spill=OFF"); e != nil {
		conn.Close()
		return nil, e
	}
	if _, e = t.execRetry("BEGIN IMMEDIATE"); e != nil {
		t.release()
		return nil, e
	}
	t.active = true
	return t, nil
}
func (t *writeTransaction) execRetry(query string, args ...any) (sql.Result, error) {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		res, e := t.conn.ExecContext(t.ctx, query, args...)
		if e == nil {
			return res, nil
		}
		if !sqliteBusy(e) {
			return nil, e
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("catalog remained busy for two minutes: %w", e)
		}
		select {
		case <-t.ctx.Done():
			return nil, t.ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
func (t *writeTransaction) Exec(query string, args ...any) (sql.Result, error) {
	return t.execRetry(query, args...)
}
func (t *writeTransaction) QueryRow(query string, args ...any) *sql.Row {
	return t.conn.QueryRowContext(t.ctx, query, args...)
}
func (t *writeTransaction) release() {
	if t.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = t.conn.ExecContext(ctx, "PRAGMA cache_spill=ON; PRAGMA busy_timeout=10000")
	_ = t.conn.Close()
	t.conn = nil
}
func (t *writeTransaction) Commit() error {
	if t == nil || !t.active {
		return sql.ErrTxDone
	}
	if _, e := t.execRetry("COMMIT"); e != nil {
		return e
	}
	t.active = false
	t.release()
	return nil
}
func (t *writeTransaction) Rollback() error {
	if t == nil || t.conn == nil {
		return nil
	}
	var e error
	if t.active {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, e = t.conn.ExecContext(ctx, "ROLLBACK")
		cancel()
		t.active = false
	}
	t.release()
	return e
}
