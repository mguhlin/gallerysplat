package library

import (
	"context"
	"testing"
	"time"
)

func TestCommitRetriesHeldReader(t *testing.T) {
	l := openTest(t)
	ctx := context.Background()
	if e := l.SetSetting("before", "1"); e != nil {
		t.Fatal(e)
	}
	reader, e := l.DB.Conn(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	if _, e = reader.ExecContext(ctx, "BEGIN"); e != nil {
		t.Fatal(e)
	}
	rows, e := reader.QueryContext(ctx, "SELECT value FROM settings")
	if e != nil {
		t.Fatal(e)
	}
	if !rows.Next() {
		t.Fatal("reader did not acquire snapshot")
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT INTO settings(key,value) VALUES('after','2')"); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- tx.Commit() }()
	select {
	case e = <-done:
		t.Fatalf("commit did not wait for reader: %v", e)
	case <-time.After(1200 * time.Millisecond):
	}
	rows.Close()
	if _, e = reader.ExecContext(ctx, "ROLLBACK"); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("commit did not recover after reader closed")
	}
	reader.Close()
	if got := l.Setting("after"); got != "2" {
		t.Fatal("committed value missing", got)
	}
}
func TestCancelledWriterRollsBackAndConnectionRecovers(t *testing.T) {
	l := openTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec("INSERT INTO settings(key,value) VALUES('cancelled','x')"); e != nil {
		t.Fatal(e)
	}
	cancel()
	if e = tx.Commit(); e == nil {
		t.Fatal("cancelled transaction committed")
	}
	_ = tx.Rollback()
	if got := l.Setting("cancelled"); got != "" {
		t.Fatal("cancelled value persisted")
	}
	if e = l.SetSetting("healthy", "yes"); e != nil {
		t.Fatal("connection remained poisoned", e)
	}
}
