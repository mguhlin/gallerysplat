package desktop

import (
	"context"
	"gallerysplat/internal/library"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeMediaTransportBoundaries(t *testing.T) {
	l, e := library.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	src := t.TempDir()
	body := []byte("synthetic video bytes")
	if e = os.WriteFile(filepath.Join(src, "sample.mp4"), body, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	page, _ := l.List(library.Filter{})
	m, e := StartMedia(l)
	if e != nil {
		t.Fatal(e)
	}
	defer m.Close()
	url := m.Base + page.Items[0].ID + "/original"
	for _, v := range []struct {
		method, url, origin, host, rangeHeader string
		status                                 int
	}{{"GET", url, "", "", "bytes=1-4", 206}, {"GET", m.Origin + "/wrong/media/" + page.Items[0].ID + "/original", "", "", "", 404}, {"GET", url, "https://untrusted.invalid", "", "", 403}, {"GET", url, "", "untrusted.invalid", "", 403}, {"POST", url, "", "", "", 403}, {"GET", url, "wails://localhost", "", "", 200}} {
		r, _ := http.NewRequest(v.method, v.url, nil)
		if v.origin != "" {
			r.Header.Set("Origin", v.origin)
		}
		if v.host != "" {
			r.Host = v.host
		}
		if v.rangeHeader != "" {
			r.Header.Set("Range", v.rangeHeader)
		}
		res, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(res.Body)
		res.Body.Close()
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != v.status {
			t.Fatalf("%+v got %d: %s", v, res.StatusCode, b)
		}
		if v.status == 206 && !strings.EqualFold(string(b), string(body[1:5])) {
			t.Fatal("range bytes changed")
		}
	}
}
