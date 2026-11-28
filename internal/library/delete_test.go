package library

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image/color"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func deleteFixture(t *testing.T, l *Library) (string, []Item) {
	t.Helper()
	src := t.TempDir()
	photo(t, src, "2020/first.jpg", color.RGBA{R: 220, A: 255})
	photo(t, src, "2021/second.jpg", color.RGBA{B: 220, A: 255})
	if e := os.WriteFile(filepath.Join(src, "clip.mp4"), []byte("synthetic-video"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, e := l.List(Filter{})
	if e != nil || len(p.Items) != 3 {
		t.Fatal(p, e)
	}
	return src, p.Items
}

func TestDeleteMediaAndDerivedFilesPreservesSourcesAndOtherItems(t *testing.T) {
	l := openTest(t)
	ctx := context.Background()
	src, items := deleteFixture(t, l)
	db, e := l.faceStore(true)
	if e != nil {
		t.Fatal(e)
	}
	groups := []facePrototype{}
	for _, i := range items {
		if e = saveFaceResult(ctx, db, i.ID, []detectedFace{syntheticFace(0)}, &groups); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(l.Dir, "thumbs", i.ID+".jpg"), []byte("thumb"), 0600); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(l.Dir, "previews", i.ID+".mp4"), []byte("preview"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = l.ApplyFaceGroup(ctx, groups[0].id, "Test Person"); e != nil {
		t.Fatal(e)
	}
	before := map[string][]byte{}
	for _, i := range items {
		full, err := l.Get(i.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range full.Sources {
			before[p], err = os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	ids := []string{items[0].ID, items[1].ID}
	// A move recovery may have retained an old copy; deletion must remove it too.
	oldPath := items[0].Path
	oldBytes, e := os.ReadFile(filepath.Join(l.Dir, oldPath))
	if e != nil {
		t.Fatal(e)
	}
	if e = l.Move(ctx, items[0].ID, "2022/Moved album"); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(l.Dir, oldPath), oldBytes, 0600); e != nil {
		t.Fatal(e)
	}
	items[0], e = l.Get(items[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	result, e := l.Delete(ctx, ids)
	if e != nil || result.Deleted != 2 || result.Pending != 0 {
		t.Fatal(result, e)
	}
	if _, e = l.Root.Stat(oldPath); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("retained move copy not deleted", e)
	}
	for _, i := range items[:2] {
		if _, err := l.Get(i.ID); !errors.Is(err, sql.ErrNoRows) {
			t.Fatal("deleted item still in catalog", err)
		}
		for _, p := range deletionPaths(i.ID, i.Path) {
			if _, err := l.Root.Stat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("file retained", p, err)
			}
		}
		for _, table := range []string{"faces", "face_applied", "face_scans"} {
			var n int
			if e = db.QueryRow("SELECT count(*) FROM "+table+" WHERE media_id=?", i.ID).Scan(&n); e != nil || n != 0 {
				t.Fatal(table, n, e)
			}
		}
		w := httptest.NewRecorder()
		l.Media(w, httptest.NewRequest("GET", "/", nil), i.ID, "thumb")
		if w.Code != 404 {
			t.Fatal("deleted thumbnail accessible", w.Code)
		}
	}
	for p, want := range before {
		got, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("source changed", p, err)
		}
	}
	if _, e = l.Root.Stat(items[2].Path); e != nil {
		t.Fatal("survivor removed", e)
	}
	p, _ := l.List(Filter{})
	if p.Total != 1 || len(p.Items[0].People) != 1 {
		t.Fatal("survivor classification changed", p)
	}
	if _, e = l.Delete(ctx, []string{items[2].ID}); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = db.QueryRow("SELECT count(*) FROM face_groups").Scan(&n); e != nil || n != 0 {
		t.Fatal("empty group prototype retained", n, e)
	}
	// An explicit future import may restore the original files.
	if p, err := l.Import(ctx, src, nil); err != nil || p.Imported != 3 {
		t.Fatal("reimport behavior", p, err)
	}
}

func TestDeleteRejectsInvalidBatchAndActiveWriters(t *testing.T) {
	l := openTest(t)
	_, items := deleteFixture(t, l)
	id := items[0].ID
	for _, ids := range [][]string{nil, {id, id}, {id, strings.Repeat("f", 64)}, {"../../catalog.sqlite"}, make([]string, 501)} {
		if _, e := l.Delete(context.Background(), ids); e == nil {
			t.Fatal("invalid batch accepted", ids)
		}
		if p, _ := l.List(Filter{}); p.Total != 3 {
			t.Fatal("invalid batch partially deleted", p.Total)
		}
		if _, e := l.Root.Stat(items[0].Path); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := l.Delete(ctx, []string{id}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	lock, e := l.deletionFaceLock()
	if e != nil {
		t.Fatal(e)
	}
	_, e = l.Delete(context.Background(), []string{id})
	unlockWriter(lock)
	lock.Close()
	if e == nil || !strings.Contains(e.Error(), "stop face analysis") {
		t.Fatal("active analysis not protected", e)
	}
	other, e := Open(l.Dir)
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close()
	if e = lockWriter(l.writer); e != nil {
		t.Fatal(e)
	}
	_, e = other.Delete(context.Background(), []string{id})
	unlockWriter(l.writer)
	if e == nil {
		t.Fatal("external writer not protected")
	}
}

func TestDeleteRejectsCorruptPathsAndSymlinks(t *testing.T) {
	l := openTest(t)
	_, items := deleteFixture(t, l)
	i := items[0]
	for _, path := range []string{"catalog.sqlite", "media/../catalog.sqlite", "/outside/file.jpg", "thumbs/elsewhere.jpg", "media/2020"} {
		if _, e := l.DB.Exec("UPDATE media SET path=? WHERE id=?", path, i.ID); e != nil {
			t.Fatal(e)
		}
		if _, e := l.Delete(context.Background(), []string{i.ID}); e == nil {
			t.Fatal("corrupt path authorized", path)
		}
	}
	outside := photo(t, t.TempDir(), "sentinel.jpg", color.RGBA{G: 110, A: 255})
	if e := os.Symlink(filepath.Dir(outside), filepath.Join(l.Dir, "media", "linked")); e != nil {
		t.Skip("symlinks unavailable", e)
	}
	if _, e := l.DB.Exec("UPDATE media SET path='media/linked/sentinel.jpg' WHERE id=?", i.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := l.Delete(context.Background(), []string{i.ID}); e == nil {
		t.Fatal("linked source accepted")
	}
	if _, e := os.Stat(outside); e != nil {
		t.Fatal("outside sentinel changed", e)
	}
	if _, e := l.Root.Stat(i.Path); e != nil {
		t.Fatal("managed original changed on rejection", e)
	}
}

func TestDeleteResumesCommittedJournalAfterInterruption(t *testing.T) {
	dir := t.TempDir()
	l, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	_, items := deleteFixture(t, l)
	i := items[0]
	if _, e = l.DB.Exec("INSERT INTO deletions(id,path) VALUES(?,?)", i.ID, i.Path); e != nil {
		t.Fatal(e)
	}
	if e = l.Update(Update{IDs: []string{items[1].ID}, People: []string{"Changed"}}); e == nil {
		t.Fatal("pending cleanup must block later writes")
	}
	if e = l.Root.Remove(i.Path); e != nil {
		t.Fatal(e)
	}
	if e = l.Close(); e != nil {
		t.Fatal(e)
	}
	l, e = Open(dir)
	if e != nil {
		t.Fatal("resume interrupted deletion", e)
	}
	defer l.Close()
	if _, e = l.Get(i.ID); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("interrupted deletion not completed", e)
	}
	var n int
	if e = l.DB.QueryRow("SELECT count(*) FROM deletions").Scan(&n); e != nil || n != 0 {
		t.Fatal("journal not cleared", n, e)
	}
	if p, _ := l.List(Filter{}); p.Total != 2 {
		t.Fatal("recovery affected other items", p)
	}
}

func TestDeleteCleanupFailureRetainsJournalForRetry(t *testing.T) {
	dir := t.TempDir()
	l, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	_, items := deleteFixture(t, l)
	i := items[0]
	if _, e = l.DB.Exec("INSERT INTO deletions(id,path) VALUES(?,?)", i.ID, i.Path); e != nil {
		t.Fatal(e)
	}
	blocked := filepath.Join(dir, "previews", i.ID+".mp4")
	if e = os.Mkdir(blocked, 0700); e != nil {
		t.Fatal(e)
	}
	if e = l.finishDeletions(context.Background()); e == nil {
		t.Fatal("non-regular preview should prevent cleanup")
	}
	var n int
	if e = l.DB.QueryRow("SELECT count(*) FROM deletions").Scan(&n); e != nil || n != 1 {
		t.Fatal("cleanup error discarded retry journal", n, e)
	}
	if e = l.Close(); e != nil {
		t.Fatal(e)
	}
	// Fix the external filesystem problem and reopen to finish accepted cleanup.
	if e = os.Remove(blocked); e != nil {
		t.Fatal(e)
	}
	l, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if p, _ := l.List(Filter{}); p.Total != 2 {
		t.Fatal("cleanup retry did not finish", p)
	}
}
