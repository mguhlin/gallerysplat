package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func photo(t *testing.T, root, rel string, c color.RGBA) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	im := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			im.SetRGBA(x, y, c)
		}
	}
	if e = jpeg.Encode(f, im, nil); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return p
}
func openTest(t *testing.T) *Library {
	t.Helper()
	l, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func TestConfirmedPeopleOverrideFolderSuggestions(t *testing.T) {
	l := openTest(t)
	src := t.TempDir()
	photo(t, src, "ExampleOne/2020/photo.jpg", color.RGBA{R: 180, A: 255})
	if e := l.SetNameHints([]string{"ExampleOne", "ExampleTwo"}); e != nil {
		t.Fatal(e)
	}
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, e := l.List(Filter{Person: "ExampleOne"})
	if e != nil || p.Total != 1 {
		t.Fatal(p, e)
	}
	id := p.Items[0].ID
	if e = l.Update(Update{IDs: []string{id}, People: []string{"ExampleTwo"}, Mode: "add"}); e != nil {
		t.Fatal(e)
	}
	p, e = l.List(Filter{Person: "ExampleOne"})
	if e != nil || p.Total != 0 {
		t.Fatal("folder suggestion still controls membership", p, e)
	}
	p, e = l.List(Filter{Person: "ExampleTwo"})
	if e != nil || p.Total != 1 {
		t.Fatal("confirmed person missing", p, e)
	}
	// Older catalogs can retain obsolete hints. Reads and counts must ignore them.
	if _, e = l.DB.Exec("UPDATE media SET suggested=? WHERE id=?", encoded([]string{"ExampleOne"}), id); e != nil {
		t.Fatal(e)
	}
	i, e := l.Get(id)
	if e != nil || len(i.Suggested) != 0 {
		t.Fatal("stale hints exposed", i, e)
	}
	stats, e := l.Stats()
	if e != nil || stats.People["ExampleOne"] != 0 || stats.People["ExampleTwo"] != 1 {
		t.Fatal(stats, e)
	}
	if _, e = l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, e = l.List(Filter{Person: "ExampleOne"})
	if e != nil || p.Total != 0 {
		t.Fatal("rescan restored an overridden suggestion", p, e)
	}
	if e = l.Update(Update{IDs: []string{id}, People: []string{"ExampleOne"}, Mode: "add"}); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"ExampleOne", "ExampleTwo"} {
		p, e = l.List(Filter{Person: name})
		if e != nil || p.Total != 1 {
			t.Fatal("explicit multiple people must remain", p, e)
		}
	}
}
func TestImportDedupClassificationMove(t *testing.T) {
	ctx := context.Background()
	src := t.TempDir()
	p := photo(t, src, "ExampleOne/2021/photo.jpg", color.RGBA{R: 200, A: 255})
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	other := filepath.Join(src, "ExampleTwo")
	_ = os.MkdirAll(other, 0700)
	if e = os.WriteFile(filepath.Join(other, "copy.jpg"), b, 0600); e != nil {
		t.Fatal(e)
	}
	photo(t, src, "zMedia/ignored.jpg", color.RGBA{B: 200, A: 255})
	l := openTest(t)
	_ = l.SetNameHints([]string{"ExampleOne", "ExampleTwo"})
	v, e := l.Import(ctx, src, nil)
	if e != nil {
		t.Fatal(e)
	}
	if v.Imported != 1 || v.Duplicates != 1 || v.Scanned != 2 {
		t.Fatalf("wrong counts: %+v", v)
	}
	items, e := l.List(Filter{})
	if e != nil {
		t.Fatal(e)
	}
	i, e := l.Get(items.Items[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	if i.Year != 2021 || !strings.Contains(strings.Join(i.Suggested, ","), "ExampleTwo") || len(i.Sources) != 2 {
		t.Fatalf("lost metadata: %+v", i)
	}
	if e = l.Update(Update{IDs: []string{i.ID}, Mode: "add", Labels: []string{"birthday"}, Confirm: true}); e != nil {
		t.Fatal(e)
	}
	i, e = l.Get(i.ID)
	if e != nil || len(i.People) != 2 || len(i.Suggested) != 0 {
		t.Fatalf("classification: %+v %v", i, e)
	}
	old := i.Path
	if e = l.Move(ctx, i.ID, "2021/Family birthdays"); e != nil {
		t.Fatal(e)
	}
	i, e = l.Get(i.ID)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(i.Path, "\\") {
		t.Fatal("catalog paths must use portable forward slashes")
	}
	if i.Path == old {
		t.Fatal("file did not move")
	}
	if _, e = l.Root.Stat(old); !os.IsNotExist(e) {
		t.Fatal("old managed copy retained", e)
	}
	if e = l.Verify(ctx); e != nil {
		t.Fatal(e)
	}
	after, e := os.ReadFile(p)
	if e != nil || string(after) != string(b) {
		t.Fatal("source changed")
	}
	v, e = l.Import(ctx, src, nil)
	if e != nil || v.Skipped != 2 || v.Imported != 0 {
		t.Fatalf("resume: %+v %v", v, e)
	}
	if _, e = l.Thumbnail(ctx, i.ID); e != nil {
		t.Fatal("thumbnail", e)
	}
}
func TestRejectTraversalAndSymlinks(t *testing.T) {
	l := openTest(t)
	src := t.TempDir()
	p := photo(t, src, "2020/photo.jpg", color.RGBA{G: 200, A: 255})
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "sentinel.jpg")
	_ = os.WriteFile(sentinel, []byte("private"), 0600)
	if e := os.Symlink(sentinel, filepath.Join(src, "link.jpg")); e != nil {
		t.Fatal(e)
	}
	_, e := l.Import(context.Background(), src, nil)
	if e != nil {
		t.Fatal(e)
	}
	page, _ := l.List(Filter{})
	if page.Total != 1 {
		t.Fatal("followed source symlink")
	}
	id := page.Items[0].ID
	for _, bad := range []string{"../outside", "/tmp/outside", "2020/../../outside", "C:\\outside", "2020//bad", "2020/CON", "2020/trailing."} {
		if e = l.Move(context.Background(), id, bad); e == nil {
			t.Fatal("allowed", bad)
		}
	}
	if e = os.Symlink(outside, filepath.Join(l.Dir, "media", "escape")); e != nil {
		t.Fatal(e)
	}
	if e = l.Move(context.Background(), id, "escape"); e == nil {
		t.Fatal("escaped library root")
	}
	if _, e = os.Stat(p); e != nil {
		t.Fatal(e)
	}
	if e = l.Verify(context.Background()); e != nil {
		t.Fatal(e)
	}
	if _, e = ValidateSource(filepath.Join(src, "zMedia")); e == nil {
		t.Fatal("allowed excluded source")
	}
}
func TestChangedSourceAndCollision(t *testing.T) {
	src := t.TempDir()
	photo(t, src, "2022/first/photo.jpg", color.RGBA{R: 210, A: 255})
	photo(t, src, "2022/second/photo.jpg", color.RGBA{B: 210, A: 255})
	l := openTest(t)
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, e := l.List(Filter{})
	if e != nil || p.Total != 2 {
		t.Fatal("same name collision", p, e)
	}
	if e = l.Verify(context.Background()); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	v, e := l.Import(ctx, src, nil)
	if e == nil || v.Imported != 0 {
		t.Fatal("cancel failed", v, e)
	}
	after, _ := l.List(Filter{})
	if after.Total != 2 {
		t.Fatal("cancel corrupted catalog")
	}
}
func TestRecoverCommittedMove(t *testing.T) {
	l := openTest(t)
	src := t.TempDir()
	photo(t, src, "photo.jpg", color.RGBA{R: 130, A: 255})
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, _ := l.List(Filter{})
	i := p.Items[0]
	dest := "media/recovered.jpg"
	f, e := l.Root.Open(i.Path)
	if e != nil {
		t.Fatal(e)
	}
	e = l.copyExclusive(context.Background(), f, dest, i.ID, i.Size, true)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = l.DB.Exec("UPDATE media SET path=? WHERE id=?", dest, i.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = l.DB.Exec("INSERT INTO moves(media_id,old_path,new_path,state) VALUES(?,?,?,'committed')", i.ID, i.Path, dest); e != nil {
		t.Fatal(e)
	}
	if e = l.recoverMoves(); e != nil {
		t.Fatal(e)
	}
	if e = l.Verify(context.Background()); e != nil {
		t.Fatal(e)
	}
	if _, e = l.Root.Stat(i.Path); !os.IsNotExist(e) {
		t.Fatal("did not finish cleanup")
	}
}
func TestMetadataAndLabels(t *testing.T) {
	for _, v := range []struct {
		path string
		want []string
	}{{"ExampleOne/Wedding2016/photo.jpg", []string{"ExampleOne"}}, {"ExampleTwoVideos/test.mp4", []string{"ExampleTwo"}}, {"Nobody.jpg", []string{}}, {"ExampleEightSurname/photo.jpg", []string{}}} {
		got := SuggestPeople(v.path, "ExampleOne", "ExampleTwo", "ExampleEight")
		if strings.Join(got, ",") != strings.Join(v.want, ",") {
			t.Fatalf("%s: %v", v.path, got)
		}
	}
	if len(SuggestPeople("UnconfiguredName/photo.jpg")) != 0 {
		t.Fatal("public application must not invent default people")
	}
	b := sha256.Sum256([]byte("a"))
	if len(hex.EncodeToString(b[:])) != 64 {
		t.Fatal("hash")
	}
	if pathYear("IMG_20031225_010203.jpg") != 2003 {
		t.Fatal("compact date not found")
	}
	if pathYear("DSC_1234.jpg") != 0 {
		t.Fatal("invented date")
	}
}

func TestSeparateWritersAreRejected(t *testing.T) {
	l := openTest(t)
	if e := lockWriter(l.writer); e != nil {
		t.Fatal(e)
	}
	tx, e := l.DB.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES('test','uncommitted')"); e != nil {
		t.Fatal(e)
	}
	other, e := Open(l.Dir)
	if e != nil {
		_ = unlockWriter(l.writer)
		t.Fatal(e)
	}
	defer other.Close()
	if e = other.Update(Update{IDs: []string{"missing"}, People: []string{"Someone"}}); e == nil || !strings.Contains(e.Error(), "another GallerySplat") {
		t.Fatalf("writer was not rejected: %v", e)
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	if e = unlockWriter(l.writer); e != nil {
		t.Fatal(e)
	}
	if e = other.Update(Update{IDs: []string{"missing"}}); e == nil || strings.Contains(e.Error(), "another GallerySplat") {
		t.Fatalf("writer lock was not released: %v", e)
	}
}

func TestPreviewRejectsEscapingCatalogPath(t *testing.T) {
	l := openTest(t)
	src := t.TempDir()
	if e := os.WriteFile(filepath.Join(src, "clip.mp4"), []byte("synthetic video"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	page, _ := l.List(Filter{})
	id := page.Items[0].ID
	if _, e := l.DB.Exec("UPDATE media SET path='../outside.mp4' WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	if e := l.MakePreview(context.Background(), id); e == nil {
		t.Fatal("preview allowed path outside library")
	}
}

func TestSelectedFolderNameProvidesContext(t *testing.T) {
	src := filepath.Join(t.TempDir(), "ExampleOne_2020")
	photo(t, src, "portrait.jpg", color.RGBA{R: 150, A: 255})
	l := openTest(t)
	_ = l.SetNameHints([]string{"ExampleOne"})
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, e := l.List(Filter{})
	if e != nil || p.Total != 1 {
		t.Fatal(p, e)
	}
	i := p.Items[0]
	if i.Year != 2020 || strings.Join(i.Suggested, ",") != "ExampleOne" {
		t.Fatalf("selected folder context lost: %+v", i)
	}
}

func TestPeopleHintsAreLocalAndHaveNoPrivateDefaults(t *testing.T) {
	l := openTest(t)
	s, e := l.Stats()
	if e != nil || len(s.People) != 0 || len(s.NameHints) != 0 {
		t.Fatal("fresh public library contains default identities", s, e)
	}
	if e = l.SetNameHints([]string{"ExampleOne", "ExampleTwo"}); e != nil {
		t.Fatal(e)
	}
	if len(l.NameHints()) != 2 {
		t.Fatal("local hints not saved")
	}
	other := openTest(t)
	if len(other.NameHints()) != 0 {
		t.Fatal("hints leaked between libraries")
	}
	if e = l.SetNameHints([]string{"invalid\nname"}); e == nil {
		t.Fatal("invalid hint accepted")
	}
	if len(l.NameHints()) != 2 {
		t.Fatal("rejected hints replaced valid settings")
	}
}

func TestChangedLocalHintsRefreshUnchangedMediaWithoutCopying(t *testing.T) {
	src := t.TempDir()
	photo(t, src, "ExampleOne/photo.jpg", color.RGBA{G: 120, A: 255})
	l := openTest(t)
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	items, _ := l.List(Filter{})
	if len(items.Items[0].Suggested) != 0 {
		t.Fatal("unexpected default hint")
	}
	if e := l.SetNameHints([]string{"ExampleOne"}); e != nil {
		t.Fatal(e)
	}
	p, e := l.Import(context.Background(), src, nil)
	if e != nil || p.Imported != 0 || p.Skipped != 1 {
		t.Fatal(p, e)
	}
	again, _ := l.Get(items.Items[0].ID)
	if strings.Join(again.Suggested, ",") != "ExampleOne" {
		t.Fatal("new hints not applied on repeat scan", again.Suggested)
	}
}

func TestEstimateImport(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.EstimateImport(context.Background()); err == nil {
		t.Fatal("expected missing folder error")
	}
	for _, name := range []string{"one.jpg", "two.mp4", "omit.txt", ".hidden/three.jpg", "duplicates/four.jpg"} {
		p := filepath.Join(dir, name)
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(p, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = l.SetSetting("source", dir); err != nil {
		t.Fatal(err)
	}
	result, err := l.EstimateImport(context.Background())
	if err != nil || result.Files != 2 || result.Bytes != 8 || result.Partial {
		t.Fatalf("estimate %+v: %v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err = l.EstimateImport(ctx); err != nil || !result.Partial {
		t.Fatalf("cancelled estimate %+v: %v", result, err)
	}
}
