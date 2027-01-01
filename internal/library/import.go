package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rwcarlsen/goexif/exif"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const allowedFormats = "mov,mp4,m4a,3gp,3g2,mj2,avi,matroska,webm,mpeg,mpegts,asf,flv,jpeg_pipe,png_pipe,gif,webp_pipe,bmp_pipe,tiff_pipe,avif,heif"

var photos = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true, ".tif": true, ".tiff": true, ".heic": true, ".heif": true, ".avif": true}
var videos = map[string]bool{".mp4": true, ".mov": true, ".m4v": true, ".avi": true, ".mkv": true, ".webm": true, ".mpg": true, ".mpeg": true, ".mts": true, ".m2ts": true, ".3gp": true, ".wmv": true, ".vob": true, ".flv": true, ".asf": true, ".3g2": true, ".ts": true}

func Kind(name string) string {
	e := strings.ToLower(filepath.Ext(name))
	if photos[e] {
		return "photo"
	}
	if videos[e] {
		return "video"
	}
	return ""
}
func excluded(path string) bool {
	for _, s := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.EqualFold(s, "zMedia") {
			return true
		}
	}
	return false
}
func ValidateSource(p string) (string, error) {
	a, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	a, e = filepath.EvalSymlinks(a)
	if e != nil {
		return "", e
	}
	if excluded(a) {
		return "", errors.New("zMedia is excluded")
	}
	s, e := os.Stat(a)
	if e != nil {
		return "", e
	}
	if !s.IsDir() {
		return "", errors.New("choose a folder")
	}
	return a, nil
}
func (l *Library) skipImportFolder(source, rel, name string) bool {
	return (rel != "." && (strings.HasPrefix(name, ".") || excluded(rel) || strings.EqualFold(name, "gallerysplat") || strings.EqualFold(name, "duplicates") || name == "node_modules")) || strings.EqualFold(filepath.Join(source, rel), l.Dir)
}

type ImportEstimate struct {
	Files   int   `json:"files"`
	Bytes   int64 `json:"bytes"`
	Partial bool  `json:"partial"`
}

// EstimateImport counts metadata only. Duplicate detection and previews happen during import.
func (l *Library) EstimateImport(ctx context.Context) (ImportEstimate, error) {
	var result ImportEstimate
	source := l.Setting("source")
	if source == "" {
		return result, errors.New("choose a folder first")
	}
	source, err := ValidateSource(source)
	if err != nil {
		return result, err
	}
	if strings.EqualFold(source, l.Dir) || strings.HasPrefix(strings.ToLower(source), strings.ToLower(l.Dir+string(filepath.Separator))) {
		return result, errors.New("choose a source outside the managed library")
	}
	src, err := os.OpenRoot(source)
	if err != nil {
		return result, err
	}
	defer src.Close()
	err = fs.WalkDir(src.FS(), ".", func(rel string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			result.Partial = true
			return fs.SkipAll
		}
		if walkErr != nil {
			result.Partial = true
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if l.skipImportFolder(source, rel, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if Kind(d.Name()) == "" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			result.Partial = true
			return nil
		}
		if info.Mode().IsRegular() {
			result.Files++
			result.Bytes += info.Size()
		}
		return nil
	})
	return result, err
}

func helper(name string) string {
	p, e := exec.LookPath(name)
	if e != nil {
		return ""
	}
	p, e = filepath.Abs(p)
	if e != nil {
		return ""
	}
	return p
}

var yearToken = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)[0-9]{2})(?:[0-9]{4})?(?:[^0-9]|$)`)

func pathYear(s string) int {
	m := yearToken.FindStringSubmatch(s)
	if len(m) > 1 {
		y, _ := strconv.Atoi(m[1])
		if y >= 1850 && y <= time.Now().Year()+1 {
			return y
		}
	}
	return 0
}
func DetectCapture(f *os.File, rel, kind string, mod time.Time) (CaptureInfo, string) {
	if kind == "photo" {
		if _, e := f.Seek(0, 0); e == nil {
			x, e := exif.Decode(io.LimitReader(f, 32<<20))
			if e == nil {
				if t, e := x.DateTime(); e == nil && t.Year() >= 1850 && t.Year() <= time.Now().Year()+1 {
					estimated := false
					source := "EXIF capture date (local camera time)"
					if _, err := x.Get(exif.DateTimeOriginal); err != nil {
						estimated = true
						source = "EXIF image time (estimated)"
					}
					value := t.Format("2006-01-02T15:04:05")
					if zone, _ := x.TimeZone(); zone != nil {
						value = t.Format(time.RFC3339)
						if !estimated {
							source = "EXIF capture date"
						}
					}
					return CaptureInfo{value, "second", estimated}, source
				}
			}
		}
	}
	if kind == "video" {
		if p := helper("ffprobe"); p != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			b, e := exec.CommandContext(ctx, p, "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", allowedFormats, "-show_entries", "format_tags=creation_time:stream_tags=creation_time", "-of", "json", f.Name()).Output()
			if e == nil && len(b) < 65536 {
				var d struct {
					Format struct {
						Tags map[string]string `json:"tags"`
					} `json:"format"`
					Streams []struct {
						Tags map[string]string `json:"tags"`
					} `json:"streams"`
				}
				if json.Unmarshal(b, &d) == nil {
					ts := d.Format.Tags["creation_time"]
					if ts == "" {
						for _, s := range d.Streams {
							if s.Tags["creation_time"] != "" {
								ts = s.Tags["creation_time"]
								break
							}
						}
					}
					if t, e := time.Parse(time.RFC3339Nano, ts); e == nil && t.Year() >= 1850 && t.Year() <= time.Now().Year()+1 {
						return CaptureInfo{t.Format(time.RFC3339), "second", false}, "video capture date"
					}
				}
			}
		}
	}
	if y := pathYear(filepath.Base(rel)); y > 0 {
		return pathCapture(filepath.Base(rel), y), "filename (estimated)"
	}
	parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
	for j := len(parts) - 1; j >= 0; j-- {
		s := parts[j]
		low := strings.ToLower(s)
		if strings.Contains(low, "googlephotos") || strings.Contains(low, "backup") || strings.Contains(low, "download") {
			continue
		}
		if y := pathYear(s); y > 0 {
			return pathCapture(s, y), "folder name (estimated)"
		}
	}
	return CaptureInfo{mod.Format("2006-01-02T15:04:05"), "second", true}, "modified time (estimated)"
}

func DetectYear(f *os.File, rel, kind string, mod time.Time) (int, string) {
	d, source := DetectCapture(f, rel, kind, mod)
	return d.YearValue(), source
}

// Match only locally configured names or people already confirmed in this library.
// The distributed application contains no family's names or surname aliases.
func peopleMatcher(names []string) func(string) []string {
	patterns := map[string]*regexp.Regexp{}
	for _, name := range names {
		patterns[name] = regexp.MustCompile(`(?i)(^|[^\pL])` + regexp.QuoteMeta(name) + `([^\pL]|$|Videos|Photos|Pics|Family|Wedding)`)
	}
	return func(path string) []string {
		out := []string{}
		for name, p := range patterns {
			if p.MatchString(path) {
				out = append(out, name)
			}
		}
		out, _ = cleanLabels(out)
		return out
	}
}
func SuggestPeople(path string, names ...string) []string { return peopleMatcher(names)(path) }

func (l *Library) Import(ctx context.Context, source string, report func(Progress)) (Progress, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return Progress{}, errors.New("another GallerySplat operation is writing this library")
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return Progress{}, e
	}
	p := Progress{Running: true, Message: "Scanning folders"}
	suggestPeople := peopleMatcher(l.NameHints())
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = l.Root.Remove("cancel-import")
	publish, finish := l.progressPublisher(p, cancel, report)
	defer func() {
		if p.Running {
			p.Running = false
			p.Message = "Import stopped"
		}
		publish(p)
		finish()
	}()
	notify := func() { publish(p) }
	notify()
	source, e := ValidateSource(source)
	if e != nil {
		return p, e
	}
	if source == l.Dir || strings.HasPrefix(source, l.Dir+string(filepath.Separator)) {
		return p, errors.New("choose a source outside the managed library")
	}
	src, e := os.OpenRoot(source)
	if e != nil {
		return p, e
	}
	defer src.Close()
	if e = l.SetSetting("source", source); e != nil {
		return p, e
	}
	logError := func(rel string, e error) {
		p.Errors++
		p.Message = e.Error()
		f, fe := l.Root.OpenFile("import-errors.jsonl", os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
		if fe == nil {
			_ = json.NewEncoder(f).Encode(map[string]any{"path": rel, "error": e.Error(), "time": time.Now().UTC()})
			_ = f.Close()
		}
		notify()
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		return p, e
	}
	defer func() { _ = tx.Rollback() }()
	batch := 0
	flushed := time.Now()
	flush := func() error {
		if err := tx.Commit(); err != nil {
			return err
		}
		var err error
		tx, err = beginWrite(ctx, l.DB)
		batch = 0
		flushed = time.Now()
		return err
	}
	walk := func(wantedKind string) error {
		return fs.WalkDir(src.FS(), ".", func(rel string, d fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				logError(rel, walkErr)
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() {
				if l.skipImportFolder(source, rel, d.Name()) {
					return fs.SkipDir
				}
				return nil
			}
			kind := Kind(d.Name())
			if kind == "" || kind != wantedKind {
				return nil
			}
			p.Scanned++
			p.Current = rel
			notify()
			contextPath := filepath.Join(filepath.Base(source), rel)
			info, e := d.Info()
			if e != nil {
				logError(rel, e)
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			abs := filepath.Join(source, rel)
			var oldID string
			var oldSize, oldMod int64
			e = tx.QueryRow("SELECT media_id,size,mtime FROM sources WHERE path=?", abs).Scan(&oldID, &oldSize, &oldMod)
			if e == nil && oldSize == info.Size() && oldMod == info.ModTime().UnixNano() {
				var managed, oldSuggestions, oldPeople string
				if tx.QueryRow("SELECT path,suggested,people FROM media WHERE id=?", oldID).Scan(&managed, &oldSuggestions, &oldPeople) == nil {
					if stat, se := l.Root.Stat(managed); se == nil && stat.Size() == oldSize {
						merged := []string{}
						seen := map[string]bool{}
						for _, name := range arr(oldPeople) {
							seen[strings.ToLower(name)] = true
						}
						candidates := []string{}
						var reviewed int
						if e = tx.QueryRow("SELECT count(*) FROM people_reviewed WHERE media_id=?", oldID).Scan(&reviewed); e != nil {
							return e
						}
						if len(arr(oldPeople)) == 0 && reviewed == 0 {
							candidates = append(arr(oldSuggestions), suggestPeople(contextPath)...)
						}
						for _, name := range candidates {
							key := strings.ToLower(name)
							if !seen[key] && len(merged) < 60 {
								seen[key] = true
								merged = append(merged, name)
							}
						}
						merged, _ = cleanLabels(merged)
						if value := encoded(merged); value != oldSuggestions {
							if _, e = tx.Exec("UPDATE media SET suggested=? WHERE id=?", value, oldID); e != nil {
								return e
							}
							batch++
							if batch >= 100 || time.Since(flushed) > 2*time.Second {
								if e = flush(); e != nil {
									return e
								}
							}
						}
						p.Skipped++
						return nil
					}
				}
			} else if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return e
			}
			f, e := src.Open(rel)
			if e != nil {
				logError(rel, e)
				return nil
			}
			defer f.Close() // close explicitly below; defer also covers early errors
			stat, e := f.Stat()
			if e != nil || !stat.Mode().IsRegular() {
				f.Close()
				logError(rel, errors.New("source is not a regular readable file"))
				return nil
			}
			id, n, e := hashReader(&contextReader{ctx: ctx, r: f})
			if e != nil {
				f.Close()
				if ctx.Err() != nil {
					return ctx.Err()
				}
				logError(rel, e)
				return nil
			}
			if n != info.Size() {
				f.Close()
				logError(rel, errors.New("source changed while reading"))
				return nil
			}
			existing, ge := scanItem(tx.QueryRow("SELECT "+columns+" FROM media WHERE id=?", id))
			if ge == nil {
				if st, se := l.Root.Stat(existing.Path); se != nil || st.Size() != n {
					f.Close()
					logError(rel, errors.New("managed copy is missing or changed; repair before reimport"))
					return nil
				}
				suggestions := []string{}
				var reviewed int
				if e = tx.QueryRow("SELECT count(*) FROM people_reviewed WHERE media_id=?", id).Scan(&reviewed); e != nil {
					return e
				}
				if len(existing.People) == 0 && reviewed == 0 {
					suggestions = append(existing.Suggested, suggestPeople(contextPath)...)
				}
				suggestions, _ = cleanLabels(suggestions)
				for _, confirmed := range existing.People {
					for k := len(suggestions) - 1; k >= 0; k-- {
						if strings.EqualFold(confirmed, suggestions[k]) {
							suggestions = append(suggestions[:k], suggestions[k+1:]...)
						}
					}
				}
				if _, e = tx.Exec("UPDATE media SET suggested=? WHERE id=?", encoded(suggestions), id); e != nil {
					return e
				}
				p.Duplicates++
			} else if !errors.Is(ge, sql.ErrNoRows) {
				f.Close()
				return ge
			} else {
				capture, ds := DetectCapture(f, contextPath, kind, info.ModTime())
				y := capture.YearValue()
				dst := filepath.ToSlash(filepath.Join("media", strconv.Itoa(y), id[:16]+"_"+safeName(d.Name())))
				if e = l.Root.MkdirAll(filepath.Dir(dst), 0700); e != nil {
					f.Close()
					logError(rel, e)
					return nil
				}
				if _, e = f.Seek(0, 0); e != nil {
					f.Close()
					logError(rel, e)
					return nil
				}
				// A crash between copy and catalog insertion leaves a recoverable verified orphan.
				if of, oe := l.Root.Open(dst); oe == nil {
					h, on, he := hashReader(of)
					of.Close()
					if he != nil || h != id || on != n {
						f.Close()
						logError(rel, errors.New("destination conflict; existing bytes preserved"))
						return nil
					}
				} else if !errors.Is(oe, fs.ErrNotExist) {
					f.Close()
					logError(rel, oe)
					return nil
				} else if e = l.copyExclusive(ctx, f, dst, id, n, false); e != nil {
					f.Close()
					if ctx.Err() != nil {
						return ctx.Err()
					}
					logError(rel, e)
					return nil
				}
				if _, e = tx.Exec("INSERT INTO media(id,name,path,kind,year,date_source,size,suggested,capture_date,date_precision,date_estimated,date_refreshed) VALUES(?,?,?,?,?,?,?,?,?,?,?,1)", id, d.Name(), dst, kind, y, ds, n, encoded(suggestPeople(contextPath)), capture.CaptureDate, capture.DatePrecision, capture.DateEstimated); e != nil {
					f.Close()
					return e
				}
				p.Imported++
			}
			f.Close()
			if _, e = tx.Exec("INSERT INTO sources(path,media_id,size,mtime) VALUES(?,?,?,?) ON CONFLICT(path) DO UPDATE SET media_id=excluded.media_id,size=excluded.size,mtime=excluded.mtime", abs, id, n, info.ModTime().UnixNano()); e != nil {
				return e
			}
			batch++
			if batch >= 100 || time.Since(flushed) > 3*time.Second {
				if err := flush(); err != nil {
					return err
				}
			}
			return nil
		})
	}
	e = walk("photo")
	if e == nil {
		e = walk("video")
	}
	if e == nil {
		if ce := tx.Commit(); ce != nil {
			e = ce
		}
	} else {
		_ = tx.Rollback()
	}
	p.Running = false
	if errors.Is(e, context.Canceled) {
		p.Message = "Stopped. Completed copies are saved; scan again to resume."
	} else if e != nil {
		p.Message = e.Error()
	} else {
		p.Message = fmt.Sprintf("Finished: %d imported, %d duplicates, %d already imported, %d errors", p.Imported, p.Duplicates, p.Skipped, p.Errors)
	}
	notify()
	return p, e
}
