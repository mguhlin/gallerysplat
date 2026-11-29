package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"gallerysplat/internal/library"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintNativeSaveAuthority(t *testing.T) {
	l, e := library.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	src := t.TempDir()
	f, e := os.Create(filepath.Join(src, "test.jpg"))
	if e != nil {
		t.Fatal(e)
	}
	jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 100, 80)), nil)
	f.Close()
	if _, e = l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	items, _ := l.List(library.Filter{})
	id := items.Items[0].ID
	s := New(l)
	defer s.Close()
	h := s.Handler()
	call := func(path string, v any, token string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(v)
		r := httptest.NewRequest("POST", path, bytes.NewReader(b))
		r.Header.Set("X-GallerySplat", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	o := library.PrintOptions{Kind: "book", Title: "Example", Paper: "A4", Orientation: "portrait", Margin: 12, Layout: 1, Fit: "fit", Placement: "top", Entries: []library.GalleryEntry{{ID: id}}}
	for _, endpoint := range []string{"print-export", "print-save", "print-preview", "capture-date", "dates-refresh", "print-delete"} {
		if w := call("/api/"+endpoint, o, ""); w.Code != 403 {
			t.Fatal("tokenless mutation accepted", endpoint, w.Code)
		}
	}
	pickerCalls := 0
	s.SavePDF = func() (string, error) { pickerCalls++; return "", nil }
	w := call("/api/print-export", o, s.token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"cancelled":true`) || pickerCalls != 1 || s.Progress().Running {
		t.Fatal("picker cancel", w.Code, w.Body.String(), pickerCalls)
	}
	b, _ := json.Marshal(o)
	var forged map[string]any
	json.Unmarshal(b, &forged)
	forged["destination"] = "/outside.pdf"
	w = call("/api/print-export", forged, s.token)
	if w.Code == 200 || pickerCalls != 1 {
		t.Fatal("renderer path accepted", w.Body.String())
	}
	o.Margin = 0
	w = call("/api/print-export", o, s.token)
	if w.Code == 200 || pickerCalls != 1 {
		t.Fatal("invalid request opened native picker")
	}
	o.Margin = 12
	s.SavePDF = nil
	w = call("/api/print-export", o, s.token)
	if w.Code == 200 {
		t.Fatal("missing native authority accepted")
	}
	w = call("/api/print-preview", o, s.token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"pages"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	s.mu.Lock()
	s.progress = library.Progress{Running: true}
	s.mu.Unlock()
	w = call("/api/capture-date", library.DateChange{IDs: []string{id}, CaptureInfo: library.CaptureInfo{CaptureDate: "2001-01-01", DatePrecision: "day"}}, s.token)
	if w.Code == 200 {
		t.Fatal("capture mutation during job")
	}
}
