package library

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A synthetic EXIF APP1 block: local camera time, orientation 6. No real media.
func exifPhoto(t *testing.T, src string) string {
	p := photo(t, src, "camera.jpg", color.RGBA{R: 90, G: 150, B: 200, A: 255})
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	var tiff bytes.Buffer
	tiff.WriteString("II")
	binary.Write(&tiff, binary.LittleEndian, uint16(42))
	binary.Write(&tiff, binary.LittleEndian, uint32(8))
	binary.Write(&tiff, binary.LittleEndian, uint16(2))
	for _, v := range []struct {
		tag, typ     uint16
		count, value uint32
	}{{0x9003, 2, 20, 38}, {0x112, 3, 1, 6}} {
		binary.Write(&tiff, binary.LittleEndian, v.tag)
		binary.Write(&tiff, binary.LittleEndian, v.typ)
		binary.Write(&tiff, binary.LittleEndian, v.count)
		binary.Write(&tiff, binary.LittleEndian, v.value)
	}
	binary.Write(&tiff, binary.LittleEndian, uint32(0))
	tiff.WriteString("2020:02:29 13:14:15\x00")
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	out := append([]byte{}, b[:2]...)
	out = append(out, 0xff, 0xe1, byte((len(payload)+2)>>8), byte(len(payload)+2))
	out = append(out, payload...)
	out = append(out, b[2:]...)
	if e = os.WriteFile(p, out, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestCapturePrecisionAndFiltering(t *testing.T) {
	ctx := context.Background()
	l := openTest(t)
	src := t.TempDir()
	p := exifPhoto(t, src)
	photo(t, src, "estimated-20200229.jpg", color.RGBA{R: 200, A: 255})
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	all, e := l.List(Filter{})
	if e != nil {
		t.Fatal(e)
	}
	var camera Item
	for _, i := range all.Items {
		if i.Name == "camera.jpg" {
			camera = i
		} else if !i.DateEstimated || i.DatePrecision != "day" || i.CaptureDate != "2020-02-29" {
			t.Fatal("filename precision", i)
		}
	}
	if camera.CaptureDate != "2020-02-29T13:14:15" || camera.DatePrecision != "second" || camera.DateEstimated {
		t.Fatal("EXIF local timestamp", camera)
	}
	filtered, e := l.List(Filter{DateFrom: "2020-02-29", DateTo: "2020-02-29"})
	if e != nil || filtered.Total != 1 {
		t.Fatal(filtered, e)
	}
	for _, d := range []CaptureInfo{{"2021-02-29", "day", false}, {"2020-13", "month", false}, {"2020-02-29", "year", false}, {"2020", "unknown", false}, {"", "day", false}} {
		if e = l.ChangeCapture(ctx, DateChange{[]string{camera.ID}, d}); e == nil {
			t.Fatal("invalid date accepted", d)
		}
	}
	if e = l.Update(Update{IDs: []string{camera.ID}, Year: 2020, Mode: "add", Labels: []string{"Vacation"}}); e != nil {
		t.Fatal(e)
	}
	i, _ := l.Get(camera.ID)
	if i.CaptureDate != camera.CaptureDate {
		t.Fatal("ordinary classification lost precision", i)
	}
	if e = l.ChangeTags(ctx, TagChange{IDs: []string{camera.ID}, Kind: "year", Tags: []string{"2020"}}); e != nil {
		t.Fatal(e)
	}
	i, _ = l.Get(camera.ID)
	if i.CaptureDate != camera.CaptureDate {
		t.Fatal("same year downgraded date", i)
	}
	d := CaptureInfo{"1999-07", "month", false}
	if e = l.ChangeCapture(ctx, DateChange{[]string{camera.ID}, d}); e != nil {
		t.Fatal(e)
	}
	if e = l.ChangeCapture(ctx, DateChange{[]string{camera.ID, strings.Repeat("0", 64)}, CaptureInfo{"2001", "year", false}}); e == nil {
		t.Fatal("missing id accepted")
	}
	i, _ = l.Get(camera.ID)
	if i.CaptureDate != "1999-07" {
		t.Fatal("failed batch partially applied", i)
	}
	os.Remove(p)
	if _, e = l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	if e = l.RefreshCaptureDates(ctx, nil); e != nil {
		t.Fatal(e)
	}
	i, _ = l.Get(camera.ID)
	if i.CaptureDate != "1999-07" || i.Year != 1999 {
		t.Fatal("manual correction replaced", i)
	}
	if _, e = l.List(Filter{DateFrom: "2020-02-30"}); e == nil {
		t.Fatal("invalid filter accepted")
	}
	if e = l.ChangeTags(ctx, TagChange{IDs: []string{camera.ID}, Kind: "year", Tags: []string{"1999"}, Remove: true}); e != nil {
		t.Fatal(e)
	}
	i, _ = l.Get(camera.ID)
	if i.CaptureDate != "" || i.DatePrecision != "unknown" || i.Year != 0 {
		t.Fatal("removed year left conflicting precise date", i)
	}
}
func TestRefreshManagedCopiesAndCancellation(t *testing.T) {
	l := openTest(t)
	ctx := context.Background()
	src := t.TempDir()
	exifPhoto(t, src)
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	all, _ := l.List(Filter{})
	id := all.Items[0].ID
	// Reproduce a legacy year-only row. Remove the source to prove refresh reads
	// managed originals and never depends on a source path or copy mtime.
	l.DB.Exec("UPDATE media SET capture_date='2020',date_precision='year',date_estimated=1,date_refreshed=0")
	os.RemoveAll(src)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if e := l.RefreshCaptureDates(cancelled, nil); e == nil {
		t.Fatal("cancel ignored")
	}
	if l.ExternalProgress().Running {
		t.Fatal("cancel left running heartbeat")
	}
	if e := l.RefreshCaptureDates(ctx, nil); e != nil {
		t.Fatal(e)
	}
	i, _ := l.Get(id)
	if i.CaptureDate != "2020-02-29T13:14:15" || i.DateEstimated {
		t.Fatal(i)
	}
	l.DB.Exec("UPDATE media SET capture_date='2020' WHERE id=?", id)
	if e := l.RefreshCaptureDates(ctx, nil); e != nil {
		t.Fatal(e)
	}
	i, _ = l.Get(id)
	if i.CaptureDate != "2020" {
		t.Fatal("checkpoint not retained")
	}
}
func TestLegacyDateMigration(t *testing.T) {
	dir := t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "catalog.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`CREATE TABLE media(id TEXT PRIMARY KEY,name TEXT,path TEXT,kind TEXT,year INTEGER,date_source TEXT,size INTEGER,people TEXT DEFAULT '[]',suggested TEXT DEFAULT '[]',labels TEXT DEFAULT '[]');CREATE TABLE sources(path TEXT,media_id TEXT,size INTEGER,mtime INTEGER);CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT);CREATE TABLE moves(id INTEGER PRIMARY KEY,media_id TEXT,old_path TEXT,new_path TEXT,state TEXT);INSERT INTO media(id,name,path,kind,year,date_source,size) VALUES('legacy','old','media/old','photo',1990,'EXIF capture date',1);PRAGMA user_version=1;`)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	l, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	i, e := l.Get("legacy")
	if e != nil || i.CaptureDate != "1990" || i.DatePrecision != "year" || i.DateEstimated {
		t.Fatal("migration invented date precision", i, e)
	}
	var version int
	l.DB.QueryRow("PRAGMA user_version").Scan(&version)
	backups, _ := filepath.Glob(filepath.Join(dir, "catalog-before-capture-dates-*.sqlite"))
	if len(backups) != 1 {
		t.Fatal("missing migration backup", backups)
	}
	bdb, e := sql.Open("sqlite", backups[0])
	if e != nil {
		t.Fatal(e)
	}
	defer bdb.Close()
	var backupVersion, backupCount int
	bdb.QueryRow("PRAGMA user_version").Scan(&backupVersion)
	bdb.QueryRow("SELECT count(*) FROM media").Scan(&backupCount)
	if backupVersion != 1 || backupCount != 1 {
		t.Fatal("migration backup is not the intact original catalog", backupVersion, backupCount)
	}
	if version != 2 {
		t.Fatal(version)
	}
}
