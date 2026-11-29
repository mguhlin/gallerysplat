package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	_ "modernc.org/sqlite"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Library struct {
	DB         *sql.DB
	Dir        string
	Root       *os.Root
	mu         sync.Mutex
	writer     *os.File
	faceMu     sync.Mutex
	faceDB     *sql.DB
	faceEditMu sync.Mutex
	contentMu  sync.RWMutex
}
type Item struct {
	CaptureInfo
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Kind       string   `json:"kind"`
	Year       int      `json:"year"`
	DateSource string   `json:"dateSource"`
	Size       int64    `json:"size"`
	People     []string `json:"people"`
	Suggested  []string `json:"suggested"`
	Labels     []string `json:"labels"`
	Sources    []string `json:"sources,omitempty"`
}
type Filter struct {
	Search, Person, Label, Kind, Review string
	DateFrom, DateTo                    string
	Year, Offset, Limit                 int
}
type Page struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
type Stats struct {
	Total     int            `json:"total"`
	Photos    int            `json:"photos"`
	Videos    int            `json:"videos"`
	Bytes     int64          `json:"bytes"`
	Years     map[string]int `json:"years"`
	People    map[string]int `json:"people"`
	Review    int            `json:"review"`
	Source    string         `json:"source"`
	Data      string         `json:"data"`
	NameHints []string       `json:"nameHints"`
	Labels    map[string]int `json:"labels"`
	FFmpeg    bool           `json:"ffmpeg"`
}
type Progress struct {
	Kind       string `json:"kind,omitempty"`
	Total      int    `json:"total,omitempty"`
	Faces      int    `json:"faces,omitempty"`
	Groups     int    `json:"groups,omitempty"`
	Running    bool   `json:"running"`
	Scanned    int    `json:"scanned"`
	Imported   int    `json:"imported"`
	Duplicates int    `json:"duplicates"`
	Skipped    int    `json:"skipped"`
	Errors     int    `json:"errors"`
	Current    string `json:"current"`
	Message    string `json:"message"`
}

func Open(dir string) (*Library, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(abs, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	for _, p := range []string{"media", "thumbs", "previews", "staging"} {
		if err = root.MkdirAll(p, 0700); err != nil {
			root.Close()
			return nil, err
		}
	}
	portableDBPath := filepath.ToSlash(filepath.Join(abs, "catalog.sqlite"))
	if len(portableDBPath) >= 3 && portableDBPath[1] == ':' && portableDBPath[2] == '/' {
		portableDBPath = "/" + portableDBPath
	}
	dbURL := url.URL{Scheme: "file", Path: portableDBPath}
	dbQuery := url.Values{}
	dbQuery.Add("_pragma", "busy_timeout(10000)")
	dbQuery.Add("_pragma", "synchronous(FULL)")
	dbURL.RawQuery = dbQuery.Encode()
	db, err := sql.Open("sqlite", dbURL.String())
	if err != nil {
		root.Close()
		return nil, err
	}
	db.SetMaxOpenConns(4)
	writer, err := root.OpenFile(".writer.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		db.Close()
		root.Close()
		return nil, err
	}
	l := &Library{DB: db, Dir: abs, Root: root, writer: writer}
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		l.Close()
		return nil, err
	}
	if version > 2 {
		l.Close()
		return nil, fmt.Errorf("library schema %d requires a newer GallerySplat", version)
	}
	if version == 0 {
		_, err = db.Exec(`PRAGMA journal_mode=DELETE; PRAGMA synchronous=FULL; PRAGMA busy_timeout=10000;
 CREATE TABLE IF NOT EXISTS media(id TEXT PRIMARY KEY,name TEXT NOT NULL,path TEXT NOT NULL UNIQUE,kind TEXT NOT NULL,year INTEGER NOT NULL,date_source TEXT NOT NULL,size INTEGER NOT NULL,people TEXT NOT NULL DEFAULT '[]',suggested TEXT NOT NULL DEFAULT '[]',labels TEXT NOT NULL DEFAULT '[]');
 CREATE TABLE IF NOT EXISTS sources(path TEXT PRIMARY KEY,media_id TEXT NOT NULL,size INTEGER NOT NULL,mtime INTEGER NOT NULL);
 CREATE INDEX IF NOT EXISTS sources_media ON sources(media_id);
 CREATE INDEX IF NOT EXISTS media_year ON media(year);
 CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS moves(id INTEGER PRIMARY KEY,media_id TEXT NOT NULL,old_path TEXT NOT NULL,new_path TEXT NOT NULL,state TEXT NOT NULL);
 PRAGMA user_version=1;`)
		if err != nil {
			l.Close()
			return nil, err
		}
	}
	if err = lockWriter(l.writer); err != nil {
		if version < 2 {
			l.Close()
			return nil, errors.New("close other GallerySplat operations before upgrading this library")
		}
		return l, nil
	} else {
		defer unlockWriter(l.writer)
		if err = l.migrateDates(); err != nil {
			l.Close()
			return nil, err
		}
		if err = l.ensureDeletions(); err == nil {
			_, err = l.DB.Exec("CREATE TABLE IF NOT EXISTS people_reviewed(media_id TEXT PRIMARY KEY)")
			if err == nil {
				err = l.recoverDeletions()
			}
		}
		if err == nil {
			err = l.recoverMoves()
		}
		if err != nil {
			l.Close()
			return nil, err
		}
	}
	return l, nil
}
func (l *Library) Close() error {
	l.faceMu.Lock()
	if l.faceDB != nil {
		_ = l.faceDB.Close()
	}
	l.faceMu.Unlock()
	if l.writer != nil {
		_ = l.writer.Close()
	}
	e := l.DB.Close()
	r := l.Root.Close()
	return errors.Join(e, r)
}
func arr(s string) []string {
	a := []string{}
	_ = json.Unmarshal([]byte(s), &a)
	if a == nil {
		return []string{}
	}
	return a
}
func encoded(a []string) string {
	if a == nil {
		a = []string{}
	}
	b, _ := json.Marshal(a)
	return string(b)
}
func scanItem(s interface{ Scan(...any) error }) (Item, error) {
	var i Item
	var p, g, t string
	err := s.Scan(&i.ID, &i.Name, &i.Path, &i.Kind, &i.Year, &i.DateSource, &i.Size, &p, &g, &t, &i.CaptureDate, &i.DatePrecision, &i.DateEstimated)
	i.People = arr(p)
	i.Suggested = arr(g)
	if len(i.People) > 0 {
		i.Suggested = []string{}
	}
	i.Labels = arr(t)
	return i, err
}

const columns = "id,name,path,kind,year,date_source,size,people,suggested,labels,capture_date,date_precision,date_estimated"

func (l *Library) Get(id string) (Item, error) {
	i, e := scanItem(l.DB.QueryRow("SELECT "+columns+" FROM media WHERE id=?", id))
	if e != nil {
		return i, e
	}
	rows, e := l.DB.Query("SELECT path FROM sources WHERE media_id=? ORDER BY path", id)
	if e != nil {
		return i, e
	}
	defer rows.Close()
	i.Sources = []string{}
	for rows.Next() {
		var p string
		if e = rows.Scan(&p); e != nil {
			return i, e
		}
		i.Sources = append(i.Sources, p)
	}
	return i, rows.Err()
}
func (l *Library) List(f Filter) (Page, error) {
	if e := validateDateRange(f.DateFrom, f.DateTo); e != nil {
		return Page{}, e
	}
	q := " FROM media WHERE 1=1"
	args := []any{}
	if f.Year < 0 {
		q += " AND year=0"
	}
	if f.Year > 0 {
		q += " AND year=?"
		args = append(args, f.Year)
	}
	if f.Kind != "" {
		q += " AND kind=?"
		args = append(args, f.Kind)
	}
	if f.Person != "" {
		q += " AND (EXISTS(SELECT 1 FROM json_each(media.people) WHERE value=?) OR (json_array_length(media.people)=0 AND EXISTS(SELECT 1 FROM json_each(media.suggested) WHERE value=?)))"
		args = append(args, f.Person, f.Person)
	}
	if f.Label != "" {
		q += " AND EXISTS(SELECT 1 FROM json_each(media.labels) WHERE value=?)"
		args = append(args, f.Label)
	}
	if f.Review == "unclassified" {
		q += " AND json_array_length(people)=0"
	}
	if f.Review == "suggested" {
		q += " AND json_array_length(people)=0 AND json_array_length(suggested)>0"
	}
	if f.Search != "" {
		q += " AND (instr(lower(name),lower(?))>0 OR instr(lower(path),lower(?))>0 OR instr(lower(people),lower(?))>0 OR instr(lower(labels),lower(?))>0 OR (json_array_length(people)=0 AND instr(lower(suggested),lower(?))>0))"
		for range 5 {
			args = append(args, f.Search)
		}
	}
	if f.DateFrom != "" || f.DateTo != "" {
		q += " AND date_estimated=0 AND date_precision IN ('day','second')"
		if f.DateFrom != "" {
			q += " AND substr(capture_date,1,10)>=?"
			args = append(args, f.DateFrom)
		}
		if f.DateTo != "" {
			q += " AND substr(capture_date,1,10)<=?"
			args = append(args, f.DateTo)
		}
	}
	page := Page{Items: []Item{}}
	if err := l.DB.QueryRow("SELECT count(*)"+q, args...).Scan(&page.Total); err != nil {
		return page, err
	}
	if f.Limit < 1 || f.Limit > 240 {
		f.Limit = 120
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := l.DB.Query("SELECT "+columns+q+" ORDER BY year DESC,name,id LIMIT ? OFFSET ?", args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		i, e := scanItem(rows)
		if e != nil {
			return page, e
		}
		page.Items = append(page.Items, i)
	}
	return page, rows.Err()
}
func (l *Library) Setting(k string) string {
	var s string
	_ = l.DB.QueryRow("SELECT value FROM settings WHERE key=?", k).Scan(&s)
	return s
}
func (l *Library) SetSetting(k, v string) error {
	_, e := l.DB.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", k, v)
	return e
}
func (l *Library) Stats() (Stats, error) {
	s := Stats{Years: map[string]int{}, People: map[string]int{}, Data: l.Dir, Source: l.Setting("source"), Labels: map[string]int{}, NameHints: l.NameHints(), FFmpeg: helper("ffmpeg") != ""}
	for _, name := range s.NameHints {
		s.People[name] = 0
	}
	e := l.DB.QueryRow("SELECT count(*),coalesce(sum(kind='photo'),0),coalesce(sum(kind='video'),0),coalesce(sum(size),0),coalesce(sum(json_array_length(people)=0),0) FROM media").Scan(&s.Total, &s.Photos, &s.Videos, &s.Bytes, &s.Review)
	if e != nil {
		return s, e
	}
	for _, v := range []struct {
		q string
		m map[string]int
	}{{"SELECT cast(year AS TEXT),count(*) FROM media GROUP BY year", s.Years}, {"SELECT value,count(DISTINCT media.id) FROM media,json_each(media.labels) GROUP BY value", s.Labels}, {"SELECT value,count(DISTINCT id) FROM (SELECT media.id,json_each.value FROM media,json_each(media.people) UNION SELECT media.id,json_each.value FROM media,json_each(media.suggested) WHERE json_array_length(media.people)=0) GROUP BY value", s.People}} {
		rows, e := l.DB.Query(v.q)
		if e != nil {
			return s, e
		}
		for rows.Next() {
			var k string
			var n int
			if e = rows.Scan(&k, &n); e != nil {
				rows.Close()
				return s, e
			}
			v.m[k] = n
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return s, e
		}
	}
	return s, nil
}

func cleanLabels(a []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	if len(a) > 60 {
		return nil, errors.New("use at most 60 labels")
	}
	for _, v := range a {
		v = strings.TrimSpace(v)
		if len(v) > 100 || strings.ContainsAny(v, "\x00\r\n") {
			return nil, errors.New("labels must be single lines under 100 bytes")
		}
		if v != "" && !seen[strings.ToLower(v)] {
			out = append(out, v)
			seen[strings.ToLower(v)] = true
		}
	}
	sort.Strings(out)
	return out, nil
}

type Update struct {
	IDs     []string `json:"ids"`
	People  []string `json:"people"`
	Labels  []string `json:"labels"`
	Year    int      `json:"year"`
	Mode    string   `json:"mode"`
	Confirm bool     `json:"confirm"`
	Dismiss bool     `json:"dismiss"`
}

func (l *Library) Update(u Update) error { return l.UpdateContext(context.Background(), u) }
func (l *Library) UpdateContext(ctx context.Context, u Update) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return errors.New("another GallerySplat operation is writing this library")
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	if len(u.IDs) < 1 || len(u.IDs) > 500 {
		return errors.New("select 1 to 500 items")
	}
	p, e := cleanLabels(u.People)
	if e != nil {
		return e
	}
	t, e := cleanLabels(u.Labels)
	if e != nil {
		return e
	}
	if u.Year != 0 && (u.Year < 1850 || u.Year > time.Now().Year()+1) {
		return errors.New("enter a valid year")
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, id := range u.IDs {
		i, e := scanItem(tx.QueryRow("SELECT "+columns+" FROM media WHERE id=?", id))
		if e != nil {
			return e
		}
		pp, tt := p, t
		if u.Mode == "add" {
			pp, e = cleanLabels(append(i.People, p...))
			if e != nil {
				return e
			}
			tt, e = cleanLabels(append(i.Labels, t...))
			if e != nil {
				return e
			}
		}
		g := i.Suggested
		if u.Dismiss {
			g = []string{}
		} else if u.Confirm {
			pp, e = cleanLabels(append(pp, g...))
			if e != nil {
				return e
			}
			g = []string{}
		} else {
			keep := []string{}
			for _, v := range g {
				found := false
				for _, n := range pp {
					if strings.EqualFold(v, n) {
						found = true
					}
				}
				if !found {
					keep = append(keep, v)
				}
			}
			g = keep
		}
		if len(pp) > 0 {
			g = []string{}
		}
		if len(pp) > 0 || (u.Mode != "add" && (len(u.People) > 0 || len(i.People) > 0)) || u.Dismiss {
			if _, e = tx.Exec("INSERT OR IGNORE INTO people_reviewed(media_id) VALUES(?)", id); e != nil {
				return e
			}
		}
		year, ds := i.Year, i.DateSource
		if u.Year > 0 && u.Year != i.Year {
			year = u.Year
			ds = "user"
			i.CaptureInfo = yearCapture(year, false)
		}
		_, e = tx.Exec("UPDATE media SET people=?,suggested=?,labels=?,year=?,date_source=?,capture_date=?,date_precision=?,date_estimated=? WHERE id=?", encoded(pp), encoded(g), encoded(tt), year, ds, i.CaptureDate, i.DatePrecision, i.DateEstimated, id)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}

var portable = regexp.MustCompile(`^[\pL\pN _().-]+$`)

func SafeFolder(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || strings.Contains(v, "\\") || strings.Contains(v, ":") || strings.HasPrefix(v, "/") {
		return "", errors.New("use a relative album such as 2024/Thanksgiving")
	}
	for _, s := range strings.Split(v, "/") {
		upper := strings.ToUpper(strings.Split(s, ".")[0])
		if s == "" || s == "." || s == ".." || len(s) > 100 || !portable.MatchString(s) || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || regexp.MustCompile(`^(CON|PRN|AUX|NUL|COM[0-9]|LPT[0-9])$`).MatchString(upper) {
			return "", errors.New("album contains an unsupported folder name")
		}
	}
	return filepath.FromSlash(v), nil
}
func safeName(v string) string {
	var b strings.Builder
	for _, r := range v {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), " .")
	if len(s) > 160 {
		s = "media" + filepath.Ext(v)
	}
	if s == "" {
		s = "media"
	}
	return s
}
func hashReader(r io.Reader) (string, int64, error) {
	h := sha256.New()
	n, e := io.Copy(h, r)
	return hex.EncodeToString(h.Sum(nil)), n, e
}
func (l *Library) copyExclusive(ctx context.Context, src io.Reader, dst, want string, size int64, syncData bool) error {
	f, e := l.Root.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			_ = l.Root.Remove(dst)
		}
	}()
	h := sha256.New()
	n, e := io.CopyBuffer(io.MultiWriter(f, h), &contextReader{ctx: ctx, r: src}, make([]byte, 4<<20))
	if e != nil {
		return e
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != want {
		return errors.New("copy verification failed; source may have changed")
	}
	if syncData {
		if e = f.Sync(); e != nil {
			return e
		}
	}
	if e = f.Close(); e != nil {
		return e
	}
	ok = true
	return nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}
func (l *Library) Move(ctx context.Context, id, folder string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return errors.New("another GallerySplat operation is writing this library")
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	album, e := SafeFolder(folder)
	if e != nil {
		return e
	}
	i, e := l.Get(id)
	if e != nil {
		return e
	}
	dst := filepath.ToSlash(filepath.Join("media", album, id[:16]+"_"+safeName(i.Name)))
	if dst == i.Path {
		return nil
	}
	if e = l.Root.MkdirAll(filepath.Dir(dst), 0700); e != nil {
		return e
	}
	f, e := l.Root.Open(i.Path)
	if e != nil {
		return e
	}
	defer f.Close()
	res, e := l.DB.Exec("INSERT INTO moves(media_id,old_path,new_path,state) VALUES(?,?,?,'copying')", id, i.Path, dst)
	if e != nil {
		return e
	}
	op, _ := res.LastInsertId()
	if e = l.copyExclusive(ctx, f, dst, id, i.Size, true); e != nil {
		_, _ = l.DB.Exec("UPDATE moves SET state='failed' WHERE id=?", op)
		return e
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("UPDATE media SET path=? WHERE id=?", dst, id); e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE moves SET state='committed' WHERE id=?", op); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if e = l.Root.Remove(i.Path); e != nil {
		return fmt.Errorf("move saved; old copy retained for recovery: %w", e)
	}
	_, e = l.DB.Exec("UPDATE moves SET state='done' WHERE id=?", op)
	return e
}
func (l *Library) recoverMoves() error {
	rows, e := l.DB.Query("SELECT id,media_id,old_path,new_path,state FROM moves WHERE state IN ('copying','committed')")
	if e != nil {
		return e
	}
	type m struct {
		n                   int64
		id, old, new, state string
	}
	ms := []m{}
	for rows.Next() {
		var v m
		if e = rows.Scan(&v.n, &v.id, &v.old, &v.new, &v.state); e != nil {
			rows.Close()
			return e
		}
		ms = append(ms, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, v := range ms {
		if v.state == "copying" {
			if _, e = l.Root.Stat(v.old); e != nil {
				return fmt.Errorf("recovery needs original managed file %s: %w", v.old, e)
			}
			_, e = l.DB.Exec("UPDATE moves SET state='recovery-copy-retained' WHERE id=?", v.n)
			if e != nil {
				return e
			}
			continue
		}
		f, e := l.Root.Open(v.new)
		if e != nil {
			return fmt.Errorf("recover move: %w", e)
		}
		h, _, e := hashReader(f)
		f.Close()
		if e != nil || h != v.id {
			return errors.New("move recovery found damaged destination; both copies retained")
		}
		if e = l.Root.Remove(v.old); e != nil && !errors.Is(e, fs.ErrNotExist) {
			return e
		}
		if _, e = l.DB.Exec("UPDATE moves SET state='done' WHERE id=?", v.n); e != nil {
			return e
		}
	}
	return nil
}

func (l *Library) NameHints() []string {
	names := arr(l.Setting("nameHints"))
	rows, e := l.DB.Query("SELECT DISTINCT value FROM media,json_each(media.people) LIMIT 60")
	if e == nil {
		for rows.Next() {
			var name string
			if rows.Scan(&name) == nil {
				names = append(names, name)
			}
		}
		rows.Close()
	}
	unique := []string{}
	seen := map[string]bool{}
	for _, name := range names {
		key := strings.ToLower(name)
		if !seen[key] && len(unique) < 60 {
			seen[key] = true
			unique = append(unique, name)
		}
	}
	out, _ := cleanLabels(unique)
	return out
}
func (l *Library) SetNameHints(names []string) error {
	clean, e := cleanLabels(names)
	if e != nil {
		return e
	}
	return l.SetSetting("nameHints", encoded(clean))
}
