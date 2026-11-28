package library

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestMediaHelpersDoNotFetchRemotePlaylists(t *testing.T) {
	if helper("ffmpeg") == "" || helper("ffprobe") == "" {
		t.Skip("optional FFmpeg helpers unavailable")
	}
	var requests atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write([]byte("synthetic")) }))
	defer s.Close()
	src := t.TempDir()
	playlist := fmt.Sprintf("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\n%s/private.ts\n#EXT-X-ENDLIST\n", s.URL)
	if e := os.WriteFile(filepath.Join(src, "untrusted.mp4"), []byte(playlist), 0600); e != nil {
		t.Fatal(e)
	}
	l := openTest(t)
	if _, e := l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	page, _ := l.List(Filter{})
	id := page.Items[0].ID
	_, _ = l.Thumbnail(context.Background(), id)
	_ = l.MakePreview(context.Background(), id)
	if requests.Load() != 0 {
		t.Fatal("media helper attempted network access")
	}
}
