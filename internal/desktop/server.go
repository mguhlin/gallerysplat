package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gallerysplat/internal/library"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui/*
var ui embed.FS

type Server struct {
	Library     *library.Library
	MediaBase   string
	MediaOrigin string
	Pick        func() (string, error)
	Export      func() (string, error)
	SaveGallery func() (string, error)
	SavePDF     func() (string, error)
	OpenLink    func(string) error
	mu          sync.Mutex
	progress    library.Progress
	cancel      context.CancelFunc
	token       string
	ctx         context.Context
	stop        context.CancelFunc
	closed      bool
	workWG      sync.WaitGroup
}

func New(l *library.Library) *Server {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	ctx, stop := context.WithCancel(context.Background())
	return &Server{Library: l, token: hex.EncodeToString(b), ctx: ctx, stop: stop}
}
func (s *Server) Close() {
	s.stop()
	s.mu.Lock()
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.workWG.Wait()
}
func (s *Server) Progress() library.Progress {
	s.mu.Lock()
	p := s.progress
	s.mu.Unlock()
	if !p.Running {
		if external := s.Library.ExternalFaceProgress(); external.Running {
			return external
		}
		if external := s.Library.ExternalProgress(); external.Running {
			return external
		}
	}
	return p
}
func (s *Server) work(fn func(context.Context) error) error {
	if s.Library.ExternalProgress().Running || s.Library.ExternalFaceProgress().Running {
		return errors.New("finish or stop the current library operation first")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("application is closing")
	}
	if s.progress.Running {
		return errors.New("wait for the current operation to finish")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	s.progress = library.Progress{Running: true, Message: "Working"}
	s.workWG.Add(1)
	go func() {
		defer s.workWG.Done()
		e := fn(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.progress.Running = false
		if e != nil {
			s.progress.Message = e.Error()
		} else if s.progress.Message == "Working" {
			s.progress.Message = "Saved"
		}
		s.cancel = nil
		cancel()
	}()
	return nil
}

func (s *Server) deleteMedia(ctx context.Context, ids []string) (result library.DeleteResult, err error) {
	if s.Library.ExternalProgress().Running || s.Library.ExternalFaceProgress().Running {
		return result, errors.New("finish or stop the current library operation before deleting")
	}
	s.mu.Lock()
	if s.closed || s.progress.Running {
		s.mu.Unlock()
		return result, errors.New("finish or stop the current library operation before deleting")
	}
	jobCtx, cancel := context.WithCancel(s.ctx)
	stopRequest := context.AfterFunc(ctx, cancel)
	s.cancel = cancel
	s.progress = library.Progress{Running: true, Kind: "delete", Message: "Deleting managed media…"}
	s.workWG.Add(1)
	s.mu.Unlock()
	defer func() {
		stopRequest()
		cancel()
		s.mu.Lock()
		s.progress.Running = false
		s.progress.Message = fmt.Sprintf("Deleted %d memories from this library and disk", result.Deleted)
		if err != nil {
			s.progress.Message = err.Error()
		}
		s.cancel = nil
		s.mu.Unlock()
		s.workWG.Done()
	}()
	return s.Library.Delete(jobCtx, ids)
}
func (s *Server) Handler() http.Handler {
	static, _ := fs.Sub(ui, "ui")
	files := http.FileServer(http.FS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; style-src 'self'; img-src 'self' data: blob:; media-src 'self' blob: "+s.MediaOrigin+"; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		// The separate loopback video transport has its own origin policy.
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/media/") {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "origin denied", http.StatusForbidden)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/background-model/"+library.BackgroundModel+"/") {
			if r.Method != "GET" && r.Method != "HEAD" {
				http.Error(w, "method not allowed", 405)
				return
			}
			name := strings.TrimPrefix(r.URL.Path, "/background-model/"+library.BackgroundModel+"/")
			f, e := library.BackgroundAsset(name)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			info, e := f.Stat()
			if e != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			http.ServeContent(w, r, name, info.ModTime(), f)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Method != "GET" && (r.Method != "POST" || r.Header.Get("X-GallerySplat") != s.token) {
				http.Error(w, "request not authorized", http.StatusForbidden)
				return
			}
			s.api(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/media/") {
			parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
			if r.Method != "GET" && r.Method != "HEAD" {
				http.Error(w, "method not allowed", 405)
				return
			}
			if len(parts) != 3 || len(parts[1]) != 64 {
				http.NotFound(w, r)
				return
			}
			s.Library.Media(w, r, parts[1], parts[2])
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "method not allowed", 405)
			return
		}
		files.ServeHTTP(w, r)
	})
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	return decodeSized(w, r, v, 256<<10)
}
func decodeSized(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return errors.New("invalid JSON request")
	}
	return nil
}
func reply(w http.ResponseWriter, v any, e error) {
	w.Header().Set("Content-Type", "application/json")
	if e != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	num := func(k string) int { n, _ := strconv.Atoi(q.Get(k)); return n }
	l := s.Library
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/api/print-font":
			w.Header().Set("Content-Type", "font/ttf")
			_, _ = w.Write(library.PrintFont(q.Get("bold") == "1"))
		case "/api/print-collections":
			v, e := l.PrintCollections()
			reply(w, v, e)
		case "/api/print-collection":
			v, e := l.PrintCollection(q.Get("id"))
			reply(w, v, e)
		case "/api/print-photo":
			var b bytes.Buffer
			e := l.PrintPreviewPhoto(r.Context(), q.Get("id"), &b)
			if e != nil {
				reply(w, nil, e)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(b.Bytes())
		case "/api/background-status":
			reply(w, map[string]bool{"ready": library.BackgroundToolsReady()}, nil)
		case "/api/photo-source":
			var b bytes.Buffer
			e := l.PhotoForEditing(r.Context(), q.Get("id"), &b)
			if e != nil {
				reply(w, nil, e)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(b.Bytes())
		case "/api/video-info":
			d, e := l.VideoInfo(r.Context(), q.Get("id"))
			reply(w, d, e)
		case "/api/faces":
			status, e := l.FaceStatus()
			if e != nil {
				reply(w, nil, e)
				return
			}
			groups, e := l.FaceGroups(num("offset"))
			reply(w, map[string]any{"status": status, "groups": groups}, e)
		case "/api/face-matches":
			matches, e := l.FaceMatches(int64(num("group")), num("offset"))
			reply(w, matches, e)
		case "/api/face-crop":
			crop, e := l.FaceCrop(q.Get("id"))
			if e != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "no-store")
			http.ServeContent(w, r, "face.jpg", time.Time{}, bytes.NewReader(crop))
		case "/api/bootstrap":
			reply(w, map[string]any{"progress": s.Progress(), "token": s.token, "mediaBase": s.MediaBase}, nil)
		case "/api/progress":
			reply(w, map[string]any{"progress": s.Progress()}, nil)
		case "/api/showcase":
			v, e := l.Showcase(r.Context(), num("limit"), num("seed"))
			reply(w, v, e)
		case "/api/state":
			v, e := l.Stats()
			reply(w, map[string]any{"stats": v, "progress": s.Progress(), "token": s.token, "mediaBase": s.MediaBase}, e)
		case "/api/items":
			v, e := l.List(library.Filter{Search: q.Get("search"), Year: num("year"), Person: q.Get("person"), Label: q.Get("label"), Kind: q.Get("kind"), Review: q.Get("review"), Offset: num("offset"), Limit: num("limit"), DateFrom: q.Get("dateFrom"), DateTo: q.Get("dateTo")})
			reply(w, v, e)
		case "/api/item":
			v, e := l.Get(q.Get("id"))
			reply(w, v, e)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.URL.Path == "/api/update" && s.Progress().Running && s.Progress().Kind != "faces" {
		reply(w, nil, errors.New("finish or stop the current operation before changing classification"))
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/faces-") && s.Progress().Running && s.Progress().Kind != "faces" {
		reply(w, nil, errors.New("wait for the current operation to finish"))
		return
	}
	switch r.URL.Path {
	case "/api/capture-date":
		var u library.DateChange
		e := decode(w, r, &u)
		if s.Progress().Running {
			e = errors.New("finish the current operation before changing capture dates")
		}
		if e == nil {
			e = l.ChangeCapture(r.Context(), u)
		}
		reply(w, map[string]bool{"saved": e == nil}, e)
	case "/api/dates-refresh":
		e := s.work(func(ctx context.Context) error {
			return l.RefreshCaptureDates(ctx, func(p library.Progress) { s.mu.Lock(); s.progress = p; s.mu.Unlock() })
		})
		reply(w, map[string]bool{"started": e == nil}, e)
	case "/api/print-save", "/api/print-preview", "/api/print-export":
		var v library.PrintOptions
		e := decodeSized(w, r, &v, 512<<10)
		if e == nil {
			e = library.ValidatePrint(v)
		}
		if e != nil {
			reply(w, nil, e)
			return
		}
		if r.URL.Path == "/api/print-save" {
			saved, e := l.SavePrintCollection(r.Context(), v)
			reply(w, saved, e)
			return
		}
		if r.URL.Path == "/api/print-preview" {
			plan, e := l.PreviewPrint(r.Context(), v)
			reply(w, plan, e)
			return
		}
		path := ""
		if s.Progress().Running {
			e = errors.New("finish or stop the current operation before exporting")
		} else if s.SavePDF == nil {
			e = errors.New("native PDF save dialog unavailable")
		} else {
			path, e = s.SavePDF()
		}
		if e == nil && path != "" {
			e = s.work(func(ctx context.Context) error {
				ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				e := l.ExportPrint(ctx, v, path)
				if e == nil {
					s.mu.Lock()
					s.progress.Message = "PDF saved. Open it in your PDF viewer to print."
					s.mu.Unlock()
				}
				return e
			})
		}
		reply(w, map[string]bool{"started": e == nil && path != "", "cancelled": e == nil && path == ""}, e)
	case "/api/print-delete":
		var v struct {
			ID string `json:"id"`
		}
		e := decode(w, r, &v)
		if e == nil {
			e = l.DeletePrintCollection(r.Context(), v.ID)
		}
		reply(w, map[string]bool{"removed": e == nil}, e)
	case "/api/open-link":
		var v struct {
			Link string `json:"link"`
		}
		e := decode(w, r, &v)
		url := ""
		switch v.Link {
		case "developer":
			url = "https://splatworks.org/wiki/about-developer"
		case "coffee":
			url = "https://buymeacoffee.com/drawsplat"
		default:
			e = errors.New("unsupported link")
		}
		if e == nil {
			if s.OpenLink == nil {
				e = errors.New("external links are unavailable in this preview host")
			} else {
				e = s.OpenLink(url)
			}
		}
		reply(w, map[string]bool{"opened": e == nil}, e)
	case "/api/background-setup":
		e := library.SetupBackgroundTools(r.Context())
		reply(w, map[string]bool{"ready": e == nil}, e)
	case "/api/background-remove":
		e := library.RemoveBackgroundTools()
		reply(w, map[string]bool{"removed": e == nil}, e)
	case "/api/tags":
		var change library.TagChange
		e := decode(w, r, &change)
		if p := s.Progress(); p.Running && p.Kind != "faces" {
			e = errors.New("finish the current operation before changing tags")
		}
		if e == nil {
			e = l.ChangeTags(r.Context(), change)
		}
		reply(w, map[string]bool{"saved": e == nil}, e)
	case "/api/photo-save":
		if p := s.Progress(); p.Running && p.Kind != "faces" {
			reply(w, nil, errors.New("finish the current operation before saving"))
			return
		}
		i, e := l.SavePhotoEdit(r.Context(), q.Get("id"), q.Get("name"), http.MaxBytesReader(w, r.Body, 64<<20))
		reply(w, i, e)
	case "/api/video-edit":
		var v library.VideoEdit
		e := decode(w, r, &v)
		if e == nil {
			e = s.work(func(ctx context.Context) error {
				items, e := l.EditVideo(ctx, v)
				if e == nil {
					s.mu.Lock()
					s.progress.Message = fmt.Sprintf("Saved %d edited video clips. Originals were kept.", len(items))
					s.mu.Unlock()
				}
				return e
			})
		}
		reply(w, map[string]bool{"started": e == nil}, e)
	case "/api/gallery-export":
		var v library.GalleryOptions
		e := decodeSized(w, r, &v, 2<<20)
		if e == nil {
			e = library.ValidateGallery(v)
		}
		path := ""
		if e == nil {
			if s.Progress().Running {
				e = errors.New("finish or stop the current library operation before exporting")
			} else if s.SaveGallery == nil {
				e = errors.New("native gallery save dialog unavailable")
			} else {
				path, e = s.SaveGallery()
			}
		}
		if e == nil && path != "" {
			e = s.work(func(ctx context.Context) error {
				e := l.ExportGallery(ctx, v, path)
				if e == nil {
					s.mu.Lock()
					s.progress.Message = "Standalone gallery saved. Extract the ZIP and open index.html."
					s.mu.Unlock()
				}
				return e
			})
		}
		reply(w, map[string]bool{"started": e == nil && path != "", "cancelled": e == nil && path == ""}, e)
	case "/api/faces-setup":
		e := s.work(func(ctx context.Context) error {
			return library.SetupFaceTools(ctx, func(p library.Progress) { s.mu.Lock(); s.progress = p; s.mu.Unlock() })
		})
		reply(w, map[string]bool{"started": e == nil}, e)
	case "/api/faces-analyze":
		if !library.FaceToolsReady() {
			reply(w, nil, errors.New("set up optional local face tools first"))
			return
		}
		e := s.work(func(ctx context.Context) error {
			e := l.AnalyzeFaces(ctx, func(p library.Progress) { s.mu.Lock(); s.progress = p; s.mu.Unlock() })
			if e == nil {
				s.mu.Lock()
				s.progress.Message = "Face analysis finished. Review groups before applying names."
				s.mu.Unlock()
			}
			return e
		})
		reply(w, map[string]bool{"started": e == nil}, e)
	case "/api/faces-apply":
		var v struct {
			Group int64  `json:"group"`
			Name  string `json:"name"`
		}
		e := decode(w, r, &v)
		saved := 0
		if e == nil {
			saved, e = l.ApplyFaceGroup(r.Context(), v.Group, v.Name)
		}
		reply(w, map[string]int{"saved": saved}, e)
	case "/api/faces-separate":
		var v struct {
			ID string `json:"id"`
		}
		e := decode(w, r, &v)
		if e == nil {
			e = l.SeparateFace(r.Context(), v.ID)
		}
		reply(w, map[string]bool{"saved": e == nil}, e)
	case "/api/faces-remove-tools", "/api/faces-clear":
		if s.Progress().Running {
			reply(w, nil, errors.New("stop the current analysis before removing face data or tools"))
			return
		}
		var e error
		if r.URL.Path == "/api/faces-clear" {
			e = l.ClearFaceAnalysis(r.Context())
		} else {
			e = library.RemoveFaceTools()
		}
		reply(w, map[string]bool{"saved": e == nil}, e)
	case "/api/name-hints":
		var v struct {
			Names []string `json:"names"`
		}
		e := decode(w, r, &v)
		if e == nil {
			e = l.SetNameHints(v.Names)
		}
		reply(w, map[string]bool{"saved": e == nil}, e)
	case "/api/export":
		if s.Export == nil {
			reply(w, nil, errors.New("native export dialog unavailable"))
			return
		}
		p, e := s.Export()
		reply(w, map[string]string{"path": p}, e)
	case "/api/pick":
		if s.Progress().Running {
			reply(w, nil, errors.New("finish or stop the current operation first"))
			return
		}
		if s.Pick == nil {
			reply(w, nil, errors.New("native folder picker unavailable"))
			return
		}
		p, e := s.Pick()
		if e == nil && p != "" {
			p, e = library.ValidateSource(p)
			if e == nil {
				e = l.SetSetting("source", p)
			}
		}
		reply(w, map[string]string{"source": p}, e)
	case "/api/estimate":
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		estimate, err := l.EstimateImport(ctx)
		reply(w, estimate, err)
	case "/api/import":
		source := l.Setting("source")
		if source == "" {
			reply(w, nil, errors.New("choose a source folder in settings first"))
			return
		}
		e := s.work(func(ctx context.Context) error {
			_, e := l.Import(ctx, source, func(p library.Progress) { s.mu.Lock(); s.progress = p; s.mu.Unlock() })
			return e
		})
		reply(w, map[string]bool{"started": e == nil}, e)
	case "/api/cancel":
		s.mu.Lock()
		if s.cancel != nil {
			s.cancel()
		} else if s.Library.ExternalFaceProgress().Running {
			_ = s.Library.RequestCancelFaces()
		} else if s.Library.ExternalProgress().Running {
			_ = s.Library.RequestCancel()
		}
		s.mu.Unlock()
		reply(w, map[string]bool{"stopping": true}, nil)
	case "/api/update":
		var u library.Update
		e := decode(w, r, &u)
		if e == nil {
			e = l.UpdateContext(r.Context(), u)
		}
		reply(w, map[string]bool{"saved": e == nil}, e)
	case "/api/delete":
		var v struct {
			IDs     []string `json:"ids"`
			Confirm bool     `json:"confirm"`
		}
		e := decode(w, r, &v)
		if e == nil && !v.Confirm {
			e = errors.New("confirm permanent deletion from this library and disk")
		}
		var result library.DeleteResult
		if e == nil {
			result, e = s.deleteMedia(r.Context(), v.IDs)
		}
		reply(w, result, e)
	case "/api/move":
		var v struct {
			IDs    []string `json:"ids"`
			Folder string   `json:"folder"`
		}
		e := decode(w, r, &v)
		if e == nil && (len(v.IDs) < 1 || len(v.IDs) > 500) {
			e = errors.New("select 1 to 500 items")
		}
		if e == nil {
			_, e = library.SafeFolder(v.Folder)
		}
		if e == nil {
			e = s.work(func(ctx context.Context) error {
				for _, id := range v.IDs {
					if e := l.Move(ctx, id, v.Folder); e != nil {
						return e
					}
				}
				return nil
			})
		}
		reply(w, map[string]bool{"started": e == nil}, e)
	case "/api/preview":
		var v struct {
			ID string `json:"id"`
		}
		e := decode(w, r, &v)
		if e == nil {
			e = s.work(func(ctx context.Context) error { return l.MakePreview(ctx, v.ID) })
		}
		reply(w, map[string]bool{"started": e == nil}, e)
	default:
		http.NotFound(w, r)
	}
}
