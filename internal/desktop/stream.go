package desktop

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"gallerysplat/internal/library"
	"net"
	"net/http"
	"strings"
	"time"
)

// MediaStream gives native WebKit a real range-capable HTTP video transport.
// Only loopback is bound; an unpredictable per-launch URL capability is required.
// It exposes video IDs only, with no filesystem or mutation API.
type MediaStream struct {
	Base   string
	Origin string
	server *http.Server
	done   chan struct{}
}

func StartMedia(l *library.Library) (*MediaStream, error) {
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	secret := make([]byte, 32)
	if _, e = rand.Read(secret); e != nil {
		listener.Close()
		return nil, e
	}
	token := hex.EncodeToString(secret)
	host := listener.Addr().String()
	origin := "http://" + host
	m := &MediaStream{Base: origin + "/" + token + "/media/", Origin: origin, done: make(chan struct{})}
	m.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 16 << 10, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		if r.Host != host || (r.Method != "GET" && r.Method != "HEAD") {
			http.Error(w, "not authorized", http.StatusForbidden)
			return
		}
		switch r.Header.Get("Origin") {
		case "", "null", "wails://localhost", "http://wails.localhost":
		default:
			http.Error(w, "origin denied", http.StatusForbidden)
			return
		}
		p := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if len(p) != 4 || len(p[0]) != len(token) || subtle.ConstantTimeCompare([]byte(p[0]), []byte(token)) != 1 || p[1] != "media" || len(p[2]) != 64 || (p[3] != "original" && p[3] != "preview") {
			http.NotFound(w, r)
			return
		}
		if _, e := hex.DecodeString(p[2]); e != nil {
			http.NotFound(w, r)
			return
		}
		i, e := l.Get(p[2])
		if e != nil || i.Kind != "video" {
			http.NotFound(w, r)
			return
		}
		l.Media(w, r, p[2], p[3])
	})}
	go func() {
		defer close(m.done)
		if e := m.server.Serve(listener); e != nil && !errors.Is(e, http.ErrServerClosed) { /* closing the listener terminates the session capability */
		}
	}()
	return m, nil
}
func (m *MediaStream) Close() error { e := m.server.Close(); <-m.done; return e }
