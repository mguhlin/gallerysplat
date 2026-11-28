package library

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"
)

// progressPublisher keeps a heartbeat during large file copies. The callback runs
// on one worker; finish waits for the final update so CLI/UI consumers do not race.
func (l *Library) progressPublisher(initial Progress, cancel context.CancelFunc, report func(Progress)) (func(Progress), func()) {
	return l.progressPublisherAt(initial, cancel, report, "import-progress", "cancel-import")
}
func (l *Library) progressPublisherAt(initial Progress, cancel context.CancelFunc, report func(Progress), name, cancelName string) (func(Progress), func()) {
	var mu sync.Mutex
	latest := initial
	stop := make(chan struct{})
	done := make(chan struct{})
	update := func(p Progress) { mu.Lock(); latest = p; mu.Unlock() }
	emit := func() {
		mu.Lock()
		p := latest
		mu.Unlock()
		b, e := json.Marshal(p)
		if e == nil {
			if f, e := l.Root.OpenFile(name+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600); e == nil {
				_, we := f.Write(b)
				ce := f.Close()
				if we == nil && ce == nil {
					_ = l.Root.Rename(name+".tmp", name+".json")
				}
			}
		}
		if report != nil {
			report(p)
		}
	}
	go func() {
		defer close(done)
		emit()
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if _, e := l.Root.Stat(cancelName); e == nil {
					cancel()
				}
				emit()
			case <-stop:
				emit()
				return
			}
		}
	}()
	return update, func() { close(stop); <-done }
}
func (l *Library) ExternalProgress() Progress     { return l.externalProgress("import-progress.json") }
func (l *Library) ExternalFaceProgress() Progress { return l.externalProgress("face-progress.json") }
func (l *Library) externalProgress(name string) Progress {
	f, e := l.Root.Open(name)
	if e != nil {
		return Progress{}
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || time.Since(s.ModTime()) > time.Minute {
		return Progress{}
	}
	var p Progress
	_ = json.NewDecoder(io.LimitReader(f, 16384)).Decode(&p)
	return p
}
func (l *Library) RequestCancel() error {
	f, e := l.Root.OpenFile("cancel-import", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	return f.Close()
}

func (l *Library) RequestCancelFaces() error {
	f, e := l.Root.OpenFile("cancel-faces", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	return f.Close()
}
