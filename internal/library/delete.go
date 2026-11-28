package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type DeleteResult struct {
	Deleted int `json:"deleted"`
	Pending int `json:"pending"`
}

func (l *Library) ensureDeletions() error {
	_, e := l.DB.Exec(`CREATE TABLE IF NOT EXISTS deletions(id TEXT PRIMARY KEY,path TEXT NOT NULL)`)
	return e
}

func (l *Library) checkPendingDeletions() error {
	var n int
	if e := l.DB.QueryRow("SELECT count(*) FROM deletions").Scan(&n); e != nil {
		return e
	}
	if n != 0 {
		return errors.New("a deletion is pending cleanup; reopen this library before making more changes")
	}
	return nil
}

// Delete removes only catalogued managed copies, never import-source files.
// A durable journal records accepted deletions before any file is unlinked.
// Reopening the library retries incomplete cleanup; no trash copy is retained.
func (l *Library) Delete(ctx context.Context, ids []string) (DeleteResult, error) {
	l.faceEditMu.Lock()
	defer l.faceEditMu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	var result DeleteResult
	if len(ids) < 1 || len(ids) > 500 {
		return result, errors.New("select 1 to 500 items")
	}
	if e := lockWriter(l.writer); e != nil {
		return result, errors.New("finish or stop the current library operation before deleting")
	}
	defer unlockWriter(l.writer)
	faceLock, e := l.deletionFaceLock()
	if e != nil {
		return result, e
	}
	defer faceLock.Close()
	defer unlockWriter(faceLock)
	l.contentMu.Lock()
	defer l.contentMu.Unlock()
	if e = ctx.Err(); e != nil {
		return result, e
	}
	if e = l.ensureDeletions(); e != nil {
		return result, e
	}
	if e = l.finishDeletions(ctx); e != nil {
		return result, fmt.Errorf("previous deletion needs cleanup; reopen the library to retry: %w", e)
	}
	items := make([]Item, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" || seen[id] {
			return result, errors.New("select distinct, valid memory IDs")
		}
		seen[id] = true
		i, err := l.Get(id)
		if err != nil {
			return result, errors.New("a selected memory is no longer available; refresh and select again")
		}
		if !strings.HasPrefix(i.Path, "media/") {
			return result, errors.New("refusing deletion outside managed media")
		}
		paths, err := l.managedDeletionPaths(i.ID, i.Path)
		if err != nil {
			return result, err
		}
		for _, path := range paths {
			if err = l.checkDeletionPath(path); err != nil {
				return result, err
			}
		}
		items = append(items, i)
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		return result, e
	}
	defer tx.Rollback()
	for _, i := range items {
		if _, e = tx.Exec("INSERT INTO deletions(id,path) VALUES(?,?)", i.ID, i.Path); e != nil {
			return result, e
		}
	}
	if e = tx.Commit(); e != nil {
		return result, e
	}
	e = l.finishDeletions(ctx)
	if countErr := l.DB.QueryRow("SELECT count(*) FROM deletions").Scan(&result.Pending); countErr != nil {
		return result, errors.Join(e, countErr)
	}
	result.Deleted = len(items) - result.Pending
	if e != nil {
		return result, fmt.Errorf("%d deleted; %d pending cleanup. Reopen this library to retry: %w", result.Deleted, result.Pending, e)
	}
	return result, nil
}

func (l *Library) deletionFaceLock() (*os.File, error) {
	f, e := l.Root.OpenFile(".faces-writer.lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = lockWriter(f); e != nil {
		f.Close()
		return nil, errors.New("stop face analysis before deleting memories, then resume it afterward")
	}
	return f, nil
}

func deletionPaths(id, path string) []string {
	return []string{path, "thumbs/" + id + ".jpg", "previews/" + id + ".mp4", "staging/" + id + ".jpg", "staging/" + id + ".mp4"}
}

func (l *Library) managedDeletionPaths(id, path string) ([]string, error) {
	paths := deletionPaths(id, path)
	seen := map[string]bool{}
	for _, p := range paths {
		seen[p] = true
	}
	// Also remove copies retained by an interrupted album move.
	rows, e := l.DB.Query("SELECT old_path,new_path FROM moves WHERE media_id=? LIMIT 1001", id)
	if e != nil {
		return nil, e
	}
	count := 0
	for rows.Next() {
		var old, next string
		if e = rows.Scan(&old, &next); e != nil {
			rows.Close()
			return nil, e
		}
		count++
		for _, p := range []string{old, next} {
			if !strings.HasPrefix(p, "media/") {
				rows.Close()
				return nil, errors.New("invalid managed move path; files retained")
			}
			if !seen[p] {
				paths = append(paths, p)
				seen[p] = true
			}
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	if count > 1000 {
		return nil, errors.New("too many retained move records for this memory; files retained")
	}
	for _, p := range paths {
		var used int
		if e = l.DB.QueryRow("SELECT count(*) FROM media WHERE path=? AND id<>?", p, id).Scan(&used); e != nil {
			return nil, e
		}
		if used != 0 {
			return nil, errors.New("a deletion path belongs to another memory; files retained")
		}
	}
	return paths, nil
}

// A corrupted catalog must never authorize deletion of arbitrary library files.
func (l *Library) checkDeletionPath(path string) error {
	parts := strings.Split(path, "/")
	if len(parts) < 2 || (parts[0] != "media" && parts[0] != "thumbs" && parts[0] != "previews" && parts[0] != "staging") || strings.ContainsAny(path, "\\:") || filepath.ToSlash(filepath.Clean(path)) != path {
		return errors.New("refusing deletion outside managed media and viewing assets")
	}
	for n, part := range parts {
		if part == "" || part == "." || part == ".." {
			return errors.New("invalid managed deletion path")
		}
		info, e := l.Root.Lstat(strings.Join(parts[:n+1], "/"))
		if errors.Is(e, fs.ErrNotExist) {
			return nil // Already missing files can still be removed from the catalog.
		}
		if e != nil {
			return e
		}
		if info.Mode()&os.ModeSymlink != 0 || (n < len(parts)-1 && !info.IsDir()) || (n == len(parts)-1 && !info.Mode().IsRegular()) {
			return errors.New("refusing to delete linked or non-regular managed files")
		}
	}
	return nil
}

func (l *Library) recoverDeletions() error {
	var n int
	if e := l.DB.QueryRow("SELECT count(*) FROM deletions").Scan(&n); e != nil || n == 0 {
		return e
	}
	f, e := l.deletionFaceLock()
	if e != nil {
		return e
	}
	defer f.Close()
	defer unlockWriter(f)
	return l.finishDeletions(context.Background())
}

func (l *Library) finishDeletions(ctx context.Context) error {
	rows, e := l.DB.QueryContext(ctx, "SELECT id,path FROM deletions ORDER BY id")
	if e != nil {
		return e
	}
	type pending struct{ id, path string }
	items := []pending{}
	for rows.Next() {
		var i pending
		if e = rows.Scan(&i.id, &i.path); e != nil {
			rows.Close()
			return e
		}
		items = append(items, i)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, i := range items {
		if len(i.id) != 64 || strings.Trim(i.id, "0123456789abcdef") != "" || !strings.HasPrefix(i.path, "media/") {
			return errors.New("invalid deletion journal; files retained")
		}
		paths, err := l.managedDeletionPaths(i.id, i.path)
		if err != nil {
			return err
		}
		for _, path := range paths {
			if e = ctx.Err(); e != nil {
				return e
			}
			if e = l.checkDeletionPath(path); e != nil {
				return e
			}
			// Open the specific managed subroot as well as checking the catalog path.
			parts := strings.SplitN(path, "/", 2)
			root, err := l.Root.OpenRoot(parts[0])
			if err != nil {
				return err
			}
			e = root.Remove(parts[1])
			root.Close()
			if e != nil && !errors.Is(e, fs.ErrNotExist) {
				return e
			}
		}
		if e = l.deleteFaceRecords(ctx, i.id); e != nil {
			return e
		}
		tx, err := beginWrite(ctx, l.DB)
		if err != nil {
			return err
		}
		for _, query := range []string{"DELETE FROM sources WHERE media_id=?", "DELETE FROM people_reviewed WHERE media_id=?", "DELETE FROM moves WHERE media_id=?", "DELETE FROM media WHERE id=?", "DELETE FROM deletions WHERE id=?"} {
			if _, e = tx.Exec(query, i.id); e != nil {
				break
			}
		}
		if e == nil {
			e = tx.Commit()
		}
		tx.Rollback()
		if e != nil {
			return e
		}
	}
	return nil
}

func (l *Library) deleteFaceRecords(ctx context.Context, id string) error {
	db, e := l.faceStore(false)
	if e != nil || db == nil {
		return e
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// Replace any prototype belonging to a deleted face with a remaining face.
	if _, e = tx.ExecContext(ctx, `UPDATE face_groups SET vector=coalesce((SELECT vector FROM faces WHERE group_id=face_groups.id AND media_id<>? ORDER BY id LIMIT 1),vector) WHERE id IN (SELECT group_id FROM faces WHERE media_id=?)`, id, id); e != nil {
		return e
	}
	for _, table := range []string{"faces", "face_scans", "face_applied"} {
		if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE media_id=?", id); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM face_groups WHERE NOT EXISTS(SELECT 1 FROM faces WHERE group_id=face_groups.id)"); e != nil {
		return e
	}
	return tx.Commit()
}
