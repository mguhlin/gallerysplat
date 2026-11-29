package library

import (
	"bytes"
	"context"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPrintOptions(id string) PrintOptions {
	return PrintOptions{Kind: "calendar", Title: "Memories - café", Paper: "A4", Orientation: "portrait", Margin: 12, Layout: 1, Fit: "fit", Placement: "top", WeekStart: 1, StartMonth: "2020-02", EndMonth: "2020-03", Cover: true, PageNumbers: true, Entries: []GalleryEntry{{ID: id, Title: "A bright day", Caption: "A caption to remember."}}}
}
func printFixture(t *testing.T) (*Library, PrintOptions) {
	l := openTest(t)
	src := t.TempDir()
	exifPhoto(t, src)
	photo(t, src, "second.jpg", color.RGBA{G: 180, A: 255})
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	p, _ := l.List(Filter{})
	return l, testPrintOptions(p.Items[0].ID)
}
func TestPrintPlanCalendarGeometryAndBooks(t *testing.T) {
	l, o := printFixture(t)
	ctx := context.Background()
	p, e := l.PreviewPrint(ctx, o)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Pages) != 2 {
		t.Fatal(p)
	}
	feb := p.Pages[0]
	found := false
	for _, s := range feb.Texts {
		if s.Text == "29" {
			found = true
		}
		if s.X < 0 || s.Y < 0 || s.Y > p.Height {
			t.Fatal("text outside page", s)
		}
	}
	if !found {
		t.Fatal("leap day missing")
	}
	for _, im := range feb.Images {
		if im.X+im.W > p.Width || im.Y+im.H > p.Height {
			t.Fatal("photo outside page", im)
		}
	}
	if len(feb.Warnings) == 0 {
		t.Fatal("small synthetic image needs resolution warning")
	}
	all, _ := l.List(Filter{})
	o.Entries = append(o.Entries, GalleryEntry{ID: all.Items[1].ID})
	o.Kind = "book"
	o.Layout = 2
	o.Fit = "fill"
	o.Orientation = "landscape"
	o.Paper = "Letter"
	p, e = l.PreviewPrint(ctx, o)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Pages) != 2 || len(p.Pages[1].Images) != 2 || p.Width != 792 || p.Height != 612 {
		t.Fatal(p)
	}
	if p.Pages[0].Images[0].ID != o.Entries[0].ID {
		t.Fatal("cover order lost")
	}
	o.Kind = "calendar"
	o.Placement = "left"
	o.Paper = "Square"
	p, e = l.PreviewPrint(ctx, o)
	if e != nil {
		t.Fatal(e)
	}
	for _, page := range p.Pages {
		for _, line := range page.Lines {
			if line.Y2 > p.Height || line.X2 > p.Width {
				t.Fatal("grid outside page", line)
			}
		}
	}
}
func TestPrintPDFPersistenceAndAuthority(t *testing.T) {
	l, o := printFixture(t)
	ctx := context.Background()
	saved, e := l.SavePrintCollection(ctx, o)
	if e != nil {
		t.Fatal(e)
	}
	read, e := l.PrintCollection(saved.ID)
	if e != nil || read.Title != o.Title || read.Entries[0].ID != o.Entries[0].ID {
		t.Fatal(read, e)
	}
	list, e := l.PrintCollections()
	if e != nil || len(list) != 1 {
		t.Fatal(list, e)
	}
	destination := filepath.Join(t.TempDir(), "calendar.pdf")
	if e = l.ExportPrint(ctx, o, destination); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(destination)
	if e != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatal("invalid PDF", e)
	}
	for _, private := range []string{"CreationDate", "ModDate", l.Dir, "camera.jpg", o.Entries[0].ID, "Exif", "/JavaScript", "/URI"} {
		if bytes.Contains(b, []byte(private)) {
			t.Fatal("unwanted metadata", private)
		}
	}
	if e = l.ExportPrint(ctx, o, destination); e == nil {
		t.Fatal("existing destination overwritten")
	}
	again, _ := os.ReadFile(destination)
	if !bytes.Equal(b, again) {
		t.Fatal("existing output changed")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	partial := filepath.Join(t.TempDir(), "cancelled.pdf")
	if e = l.ExportPrint(cancelled, o, partial); e == nil {
		t.Fatal("cancel ignored")
	}
	if _, e = os.Stat(partial); !os.IsNotExist(e) {
		t.Fatal("cancelled output retained", e)
	}
	// Saved references survive media deletion, and report the missing photo rather
	// than silently printing a different image or mutating the collection.
	if _, e = l.Delete(ctx, []string{o.Entries[0].ID}); e != nil {
		t.Fatal(e)
	}
	if _, e = l.PreviewPrint(ctx, o); e == nil {
		t.Fatal("missing photo preview accepted")
	}
	if _, e = l.PrintCollection(saved.ID); e != nil {
		t.Fatal("deletion unexpectedly removed collection", e)
	}
	if e = l.DeletePrintCollection(ctx, saved.ID); e != nil {
		t.Fatal(e)
	}
}
func TestPrintRejectsInvalidOptionsAndEscapes(t *testing.T) {
	l, base := printFixture(t)
	ctx := context.Background()
	cases := []func(*PrintOptions){func(o *PrintOptions) { o.Margin = -1 }, func(o *PrintOptions) { o.Entries = append(o.Entries, o.Entries[0]) }, func(o *PrintOptions) { o.StartMonth = "2020-00" }, func(o *PrintOptions) { o.EndMonth = "2024-01" }, func(o *PrintOptions) { o.Title = "unsupported 😀" }, func(o *PrintOptions) { o.Entries[0].Caption = strings.Repeat("x", 601) }}
	for _, change := range cases {
		o := base
		o.Entries = append([]GalleryEntry{}, base.Entries...)
		change(&o)
		if _, e := l.PreviewPrint(ctx, o); e == nil {
			t.Fatal("invalid options accepted", o)
		}
	}
	// A corrupt managed path must not expose a file outside the library.
	l.DB.Exec("UPDATE media SET path='../outside.jpg' WHERE id=?", base.Entries[0].ID)
	if _, e := l.PreviewPrint(ctx, base); e == nil {
		t.Fatal("traversal accepted")
	}
}
