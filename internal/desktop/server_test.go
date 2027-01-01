package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"gallerysplat/internal/library"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPBoundariesAndMedia(t *testing.T) {
	l, e := library.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	src := t.TempDir()
	f, e := os.Create(filepath.Join(src, "2020.jpg"))
	if e != nil {
		t.Fatal(e)
	}
	_ = jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 20, 20)), nil)
	f.Close()
	if _, e = l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	s := New(l)
	defer s.Close()
	opened := ""
	s.OpenLink = func(url string) error { opened = url; return nil }
	h := s.Handler()
	for _, path := range []string{"/api/bootstrap", "/media/unknown/original"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusForbidden || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Fatalf("cross-site response for %s: %d %v", path, rec.Code, rec.Header())
		}
	}
	call := func(method, path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("X-GallerySplat", token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := call("POST", "/api/update", `{"ids":[]}`, "")
	if w.Code != 403 {
		t.Fatal("mutation without token", w.Code)
	}
	w = call("GET", "/api/state", "", "")
	if w.Code != 200 || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal(w.Code)
	}
	var state struct {
		Token string `json:"token"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &state); e != nil {
		t.Fatal(e)
	}
	w = call("POST", "/api/open-link", `{"link":"developer"}`, state.Token)
	if w.Code != 200 || opened != "https://splatworks.org/wiki/about-developer" {
		t.Fatal("developer link", w.Code, opened)
	}
	w = call("POST", "/api/open-link", `{"link":"coffee"}`, state.Token)
	if w.Code != 200 || opened != "https://buymeacoffee.com/drawsplat" {
		t.Fatal("support link", w.Code, opened)
	}
	w = call("POST", "/api/open-link", `{"link":"file:///outside"}`, state.Token)
	if w.Code == 200 || opened != "https://buymeacoffee.com/drawsplat" {
		t.Fatal("arbitrary external target accepted")
	}
	w = call("POST", "/api/pick", `{}`, state.Token)
	if w.Code != 400 {
		t.Fatal("missing native picker must fail")
	}
	w = call("GET", "/api/bootstrap", "", "")
	var boot struct {
		Token string `json:"token"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &boot); e != nil || boot.Token != state.Token || strings.Contains(w.Body.String(), `"stats"`) {
		t.Fatal("bootstrap should not scan library stats", e, w.Body.String())
	}
	w = call("GET", "/api/progress", "", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), `"stats"`) || strings.Contains(w.Body.String(), `"token"`) {
		t.Fatal("lightweight progress endpoint", w.Code)
	}
	w = call("GET", "/api/showcase?limit=999999&seed=-1", "", "")
	var preview library.Page
	if e = json.Unmarshal(w.Body.Bytes(), &preview); e != nil || w.Code != 200 || len(preview.Items) != 1 || preview.Total != 1 {
		t.Fatal("bounded showcase endpoint", e, w.Code)
	}
	p, _ := l.List(library.Filter{})
	id := p.Items[0].ID
	w = call("GET", "/media/"+id+"/original", "", "")
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte{255, 216}) {
		t.Fatal("media", w.Code)
	}
	w = call("GET", "/media/"+id+"/original", "", "")
	if w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	s.mu.Lock()
	s.progress = library.Progress{Running: true, Kind: "faces"}
	s.mu.Unlock()
	w = call("POST", "/api/update", `{"ids":["`+id+`"],"people":["Test Person"],"mode":"add"}`, state.Token)
	if w.Code != 200 {
		t.Fatal("derived face analysis must not block ordinary classification", w.Code, w.Body.String())
	}
	w = call("POST", "/api/faces-remove-tools", `{}`, state.Token)
	if w.Code != 400 {
		t.Fatal("cannot remove tools during active analysis")
	}
	w = call("POST", "/api/delete", `{"ids":["`+id+`"],"confirm":true}`, state.Token)
	if w.Code != 400 {
		t.Fatal("cannot delete during analysis")
	}
	s.mu.Lock()
	s.progress = library.Progress{}
	s.mu.Unlock()
	for _, path := range []string{"/media/not-an-id/original", "/api/read?path=/etc/passwd", "/media/" + id + "/../../etc/passwd"} {
		w = call("GET", path, "", "")
		if w.Code == 200 {
			t.Fatal("arbitrary path exposed", path)
		}
	}
	for _, request := range []struct{ method, body, token string }{
		{"GET", "", ""},
		{"POST", `{"ids":["` + id + `"],"confirm":true}`, ""},
		{"POST", `{"ids":["` + id + `"]}`, state.Token},
		{"POST", `{"ids":["` + id + `"],"confirm":true,"path":"/outside"}`, state.Token},
	} {
		w = call(request.method, "/api/delete", request.body, request.token)
		if w.Code == 200 {
			t.Fatal("unauthorized or unconfirmed deletion", request)
		}
		if _, e = l.Get(id); e != nil {
			t.Fatal("denied request changed library", e)
		}
	}
	w = call("POST", "/api/delete", `{"ids":["`+id+`"],"confirm":true}`, state.Token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"deleted":1`) {
		t.Fatal("confirmed deletion failed", w.Code, w.Body.String())
	}
	w = call("GET", "/media/"+id+"/original", "", "")
	if w.Code != 404 {
		t.Fatal("deleted media still accessible", w.Code)
	}
	if _, e = os.Stat(filepath.Join(src, "2020.jpg")); e != nil {
		t.Fatal("import source removed", e)
	}
}
