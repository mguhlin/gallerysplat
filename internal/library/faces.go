package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type FaceGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Faces    int    `json:"faces"`
	Memories int    `json:"memories"`
	Cover    string `json:"cover"`
	Pending  int    `json:"pending"`
}
type FaceMatch struct {
	ID      string `json:"id"`
	MediaID string `json:"mediaId"`
	Name    string `json:"name"`
	Year    int    `json:"year"`
}
type FaceState struct {
	Ready   bool   `json:"ready"`
	Tools   string `json:"tools"`
	Scanned int    `json:"scanned"`
	Errors  int    `json:"errors"`
	Faces   int    `json:"faces"`
	Groups  int    `json:"groups"`
}

func (l *Library) faceStore(create bool) (*sql.DB, error) {
	l.faceMu.Lock()
	defer l.faceMu.Unlock()
	if l.faceDB != nil {
		return l.faceDB, nil
	}
	info, e := l.Root.Lstat("faces.sqlite")
	if errors.Is(e, os.ErrNotExist) {
		if !create {
			return nil, nil
		}
		f, e := l.Root.OpenFile("faces.sqlite", os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e != nil {
			return nil, e
		}
		f.Close()
	} else if e != nil {
		return nil, e
	} else if !info.Mode().IsRegular() {
		return nil, errors.New("face catalog must be an ordinary local file")
	}
	p := filepath.ToSlash(filepath.Join(l.Dir, "faces.sqlite"))
	if len(p) > 2 && p[1] == ':' {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "synchronous(FULL)")
	u.RawQuery = q.Encode()
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(3)
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS face_groups(id INTEGER PRIMARY KEY,name TEXT NOT NULL DEFAULT '',vector BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS faces(id TEXT PRIMARY KEY,media_id TEXT NOT NULL,group_id INTEGER NOT NULL,vector BLOB NOT NULL,crop BLOB NOT NULL);
 CREATE INDEX IF NOT EXISTS faces_group ON faces(group_id);CREATE INDEX IF NOT EXISTS faces_media ON faces(media_id);
 CREATE TABLE IF NOT EXISTS face_applied(group_id INTEGER NOT NULL,media_id TEXT NOT NULL,name TEXT NOT NULL,PRIMARY KEY(group_id,media_id));
 CREATE TABLE IF NOT EXISTS face_scans(media_id TEXT PRIMARY KEY,version TEXT NOT NULL,status TEXT NOT NULL);`)
	if e != nil {
		db.Close()
		return nil, e
	}
	l.faceDB = db
	return db, nil
}
func (l *Library) FaceStatus() (FaceState, error) {
	s := FaceState{Ready: FaceToolsReady()}
	s.Tools, _ = FaceToolsDir()
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return s, e
	}
	e = db.QueryRow("SELECT count(*),coalesce(sum(status='error'),0) FROM face_scans WHERE version=?", faceVersion).Scan(&s.Scanned, &s.Errors)
	if e != nil {
		return s, e
	}
	e = db.QueryRow("SELECT count(*) FROM faces").Scan(&s.Faces)
	if e != nil {
		return s, e
	}
	e = db.QueryRow("SELECT count(*) FROM face_groups WHERE EXISTS(SELECT 1 FROM faces WHERE group_id=face_groups.id)").Scan(&s.Groups)
	return s, e
}
func (l *Library) FaceGroups(offset int) ([]FaceGroup, error) {
	out := []FaceGroup{}
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return out, e
	}
	if offset < 0 {
		offset = 0
	}
	rows, e := db.Query(`SELECT g.id,g.name,count(*),count(DISTINCT f.media_id),min(f.id),count(DISTINCT CASE WHEN NOT EXISTS(SELECT 1 FROM face_applied a WHERE a.group_id=g.id AND a.media_id=f.media_id AND a.name=g.name) THEN f.media_id END) FROM face_groups g JOIN faces f ON g.id=f.group_id GROUP BY g.id ORDER BY CASE WHEN g.name='' THEN 0 ELSE 1 END,count(*) DESC,g.id LIMIT 60 OFFSET ?`, offset)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var g FaceGroup
		if e = rows.Scan(&g.ID, &g.Name, &g.Faces, &g.Memories, &g.Cover, &g.Pending); e != nil {
			return out, e
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
func (l *Library) FaceMatches(group int64, offset int) ([]FaceMatch, error) {
	out := []FaceMatch{}
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return out, e
	}
	if offset < 0 {
		offset = 0
	}
	rows, e := db.Query("SELECT id,media_id FROM faces WHERE group_id=? ORDER BY id LIMIT 80 OFFSET ?", group, offset)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var m FaceMatch
		if e = rows.Scan(&m.ID, &m.MediaID); e != nil {
			rows.Close()
			return out, e
		}
		out = append(out, m)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for n := range out {
		_ = l.DB.QueryRow("SELECT name,year FROM media WHERE id=?", out[n].MediaID).Scan(&out[n].Name, &out[n].Year)
	}
	return out, nil
}
func (l *Library) FaceCrop(id string) ([]byte, error) {
	if len(id) != 64 {
		return nil, sql.ErrNoRows
	}
	db, e := l.faceStore(false)
	if e != nil {
		return nil, e
	}
	if db == nil {
		return nil, sql.ErrNoRows
	}
	var b []byte
	e = db.QueryRow("SELECT crop FROM faces WHERE id=?", id).Scan(&b)
	return b, e
}
func encodeVector(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for n, x := range v {
		binary.LittleEndian.PutUint32(b[n*4:], math.Float32bits(x))
	}
	return b
}
func decodeVector(b []byte) ([]float32, error) {
	if len(b) != 512 {
		return nil, errors.New("invalid face vector")
	}
	v := make([]float32, 128)
	for n := range v {
		v[n] = math.Float32frombits(binary.LittleEndian.Uint32(b[n*4:]))
	}
	values := make([]float64, len(v))
	for n, x := range v {
		values[n] = float64(x)
	}
	return normalVector(values)
}
func normalVector(values []float64) ([]float32, error) {
	if len(values) != 128 {
		return nil, errors.New("invalid face vector")
	}
	var norm float64
	for _, x := range values {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, errors.New("invalid face vector")
		}
		norm += x * x
	}
	if norm < 1e-8 || norm > 100 {
		return nil, errors.New("invalid face vector")
	}
	norm = math.Sqrt(norm)
	v := make([]float32, 128)
	for n, x := range values {
		v[n] = float32(x / norm)
	}
	return v, nil
}

type facePrototype struct {
	id     int64
	vector []float32
}

func facePrototypes(db *sql.DB) ([]facePrototype, error) {
	out := []facePrototype{}
	rows, e := db.Query("SELECT id,vector FROM face_groups WHERE EXISTS(SELECT 1 FROM faces WHERE group_id=face_groups.id) LIMIT 20001")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var p facePrototype
		var b []byte
		if e = rows.Scan(&p.id, &b); e != nil {
			return nil, e
		}
		p.vector, e = decodeVector(b)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	if len(out) > 20000 {
		return nil, errors.New("too many face groups; review existing groups before continuing")
	}
	return out, rows.Err()
}
func matchFace(v []float32, groups []facePrototype, used map[int64]bool) int64 {
	best, second := float32(-1), float32(-1)
	var id int64
	for _, g := range groups {
		if used[g.id] {
			continue
		}
		var similarity float32
		for n, x := range v {
			similarity += x * g.vector[n]
		}
		if similarity > best {
			second = best
			best = similarity
			id = g.id
		} else if similarity > second {
			second = similarity
		}
	}
	if best < .55 || best-second < .06 {
		return 0
	}
	return id
}

type detectedFace struct {
	Vector []float64 `json:"vector"`
	Crop   []byte    `json:"crop"`
}

var errFaceWorker = errors.New("face worker stopped; resume analysis to retry the current memory")

func (w *faceWorker) detect(ctx context.Context, b []byte) ([]detectedFace, error) {
	timer := time.AfterFunc(45*time.Second, w.cancel)
	defer timer.Stop()
	if e := json.NewEncoder(w.input).Encode(map[string][]byte{"image": b}); e != nil {
		return nil, errors.Join(errFaceWorker, e)
	}
	if !w.output.Scan() {
		return nil, errFaceWorker
	}
	var response struct {
		Faces []detectedFace `json:"faces"`
		Error string         `json:"error"`
	}
	if e := json.Unmarshal(w.output.Bytes(), &response); e != nil {
		return nil, e
	}
	if response.Error != "" {
		return nil, errors.New(response.Error)
	}
	if len(response.Faces) > 32 {
		return nil, errors.New("face result exceeded limit")
	}
	return response.Faces, ctx.Err()
}
func saveFaceResult(ctx context.Context, db *sql.DB, id string, faces []detectedFace, groups *[]facePrototype) error {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	used := map[int64]bool{}
	newGroups := []facePrototype{}
	for n, f := range faces {
		v, e := normalVector(f.Vector)
		if e != nil {
			return e
		}
		if len(f.Crop) > 128*1024 {
			return errors.New("face crop exceeded limit")
		}
		cfg, e := jpeg.DecodeConfig(bytes.NewReader(f.Crop))
		if e != nil || cfg.Width > 160 || cfg.Height > 160 || cfg.Width < 1 || cfg.Height < 1 {
			return errors.New("invalid face crop")
		}
		group := matchFace(v, *groups, used)
		if group == 0 {
			res, e := tx.ExecContext(ctx, "INSERT INTO face_groups(vector) VALUES(?)", encodeVector(v))
			if e != nil {
				return e
			}
			group, e = res.LastInsertId()
			if e != nil {
				return e
			}
			newGroups = append(newGroups, facePrototype{group, v})
		}
		used[group] = true
		faceID := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d", faceVersion, id, n))))
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO faces(id,media_id,group_id,vector,crop) VALUES(?,?,?,?,?)", faceID, id, group, encodeVector(v), f.Crop); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO face_scans(media_id,version,status) VALUES(?,?,'done') ON CONFLICT(media_id) DO UPDATE SET version=excluded.version,status='done'", id, faceVersion); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	*groups = append(*groups, newGroups...)
	return nil
}
func (l *Library) AnalyzeFaces(ctx context.Context, report func(Progress)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	db, e := l.faceStore(true)
	if e != nil {
		return e
	}
	lock, e := l.Root.OpenFile(".faces-writer.lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = lockWriter(lock); e != nil {
		return errors.New("another GallerySplat face analysis is running")
	}
	defer unlockWriter(lock)
	if e = l.checkPendingDeletions(); e != nil {
		return e
	}
	worker, e := startFaceWorker(ctx)
	if e != nil {
		return e
	}
	defer worker.close()
	groups, e := facePrototypes(db)
	if e != nil {
		return e
	}
	p := Progress{Running: true, Kind: "faces", Message: "Analyzing local preview images"}
	if e = l.DB.QueryRowContext(ctx, "SELECT count(*) FROM media").Scan(&p.Total); e != nil {
		return e
	}
	if p.Total > 200000 {
		return errors.New("this face-analysis preview supports up to 200,000 memories per library")
	}
	done := map[string]bool{}
	rows, e := db.QueryContext(ctx, "SELECT media_id FROM face_scans WHERE version=? AND status='done' LIMIT 200001", faceVersion)
	if e != nil {
		return e
	}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		done[id] = true
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	_ = l.Root.Remove("cancel-faces")
	update, finish := l.progressPublisherAt(p, cancel, report, "face-progress", "cancel-faces")
	report = update
	completed := false
	defer func() {
		p.Running = false
		if completed {
			p.Message = "Face analysis finished. Review groups before applying names."
		} else {
			p.Message = "Face analysis paused; resume to continue."
		}
		update(p)
		finish()
	}()
	p.Scanned = len(done)
	_ = db.QueryRow("SELECT count(*) FROM faces").Scan(&p.Faces)
	p.Groups = len(groups)
	if report != nil {
		report(p)
	}
	cursor := ""
	for {
		rows, e := l.DB.QueryContext(ctx, "SELECT id FROM media WHERE id>? ORDER BY id LIMIT 100", cursor)
		if e != nil {
			return e
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			ids = append(ids, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(ids) == 0 {
			break
		}
		groups, e = facePrototypes(db)
		if e != nil {
			return e
		}
		for _, id := range ids {
			cursor = id
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if done[id] {
				continue
			}
			p.Current = ""
			path, e := l.Thumbnail(ctx, id)
			var faces []detectedFace
			if e == nil {
				file, openErr := l.Root.Open(path)
				e = openErr
				if e == nil {
					b, readErr := io.ReadAll(io.LimitReader(file, 2*1024*1024+1))
					file.Close()
					e = readErr
					if e == nil && len(b) > 2*1024*1024 {
						e = errors.New("thumbnail exceeded analysis limit")
					}
					if e == nil {
						faces, e = worker.detect(ctx, b)
					}
				}
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e == nil {
				e = saveFaceResult(ctx, db, id, faces, &groups)
			}
			if e != nil {
				p.Errors++
				if _, de := db.ExecContext(ctx, "INSERT INTO face_scans(media_id,version,status) VALUES(?,?,'error') ON CONFLICT(media_id) DO UPDATE SET status='error',version=excluded.version", id, faceVersion); de != nil {
					return de
				}
				if errors.Is(e, errFaceWorker) || worker.cmd.ProcessState != nil || !FaceToolsReady() {
					return e
				}
			} else {
				p.Faces += len(faces)
			}
			p.Scanned++
			p.Groups = len(groups)
			if report != nil {
				report(p)
			}
			if p.Faces >= 100000 || len(groups) > 20000 {
				return errors.New("analysis limit reached; existing face groups remain available")
			}
		}
	}
	completed = true
	return nil
}
func (l *Library) ApplyFaceGroup(ctx context.Context, group int64, name string) (int, error) {
	l.faceEditMu.Lock()
	defer l.faceEditMu.Unlock()
	clean, e := cleanLabels([]string{name})
	if e != nil || len(clean) != 1 {
		return 0, errors.New("enter one person's name")
	}
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return 0, errors.New("analyze faces first")
	}
	rows, e := db.QueryContext(ctx, "SELECT DISTINCT media_id FROM faces WHERE group_id=? LIMIT 100001", group)
	if e != nil {
		return 0, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return 0, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, e
	}
	if len(ids) == 0 || len(ids) > 100000 {
		return 0, errors.New("face group is empty or exceeds its limit")
	}
	if _, e = db.ExecContext(ctx, "UPDATE face_groups SET name=? WHERE id=?", clean[0], group); e != nil {
		return 0, e
	}
	saved := 0
	for start := 0; start < len(ids); start += 500 {
		end := min(start+500, len(ids))
		if e = l.UpdateContext(ctx, Update{IDs: ids[start:end], People: clean, Mode: "add"}); e != nil {
			return saved, fmt.Errorf("name saved to %d memories before interruption; retry to finish: %w", saved, e)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return saved, err
		}
		for _, id := range ids[start:end] {
			if _, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO face_applied(group_id,media_id,name) VALUES(?,?,?)", group, id, clean[0]); err != nil {
				tx.Rollback()
				return saved, err
			}
		}
		if err = tx.Commit(); err != nil {
			return saved, err
		}
		saved += end - start
	}
	return saved, nil
}
func (l *Library) SeparateFace(ctx context.Context, id string) error {
	l.faceEditMu.Lock()
	defer l.faceEditMu.Unlock()
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return sql.ErrNoRows
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var vector []byte
	var old int64
	if e = tx.QueryRowContext(ctx, "SELECT group_id,vector FROM faces WHERE id=?", id).Scan(&old, &vector); e != nil {
		return e
	}
	res, e := tx.ExecContext(ctx, "INSERT INTO face_groups(vector) VALUES(?)", vector)
	if e != nil {
		return e
	}
	group, e := res.LastInsertId()
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE faces SET group_id=? WHERE id=?", group, id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE face_groups SET vector=(SELECT vector FROM faces WHERE group_id=? ORDER BY id LIMIT 1) WHERE id=? AND EXISTS(SELECT 1 FROM faces WHERE group_id=?)", old, old, old); e != nil {
		return e
	}
	return tx.Commit()
}

func (l *Library) ClearFaceAnalysis(ctx context.Context) error {
	l.faceEditMu.Lock()
	defer l.faceEditMu.Unlock()
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return e
	}
	_, e = db.ExecContext(ctx, "DELETE FROM face_applied;DELETE FROM faces;DELETE FROM face_groups;DELETE FROM face_scans;VACUUM")
	return e
}
