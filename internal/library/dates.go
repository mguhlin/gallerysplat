package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// CaptureDate preserves the precision actually available. Local camera timestamps
// deliberately have no invented timezone; offset-bearing video timestamps retain it.
type CaptureInfo struct {
	CaptureDate   string `json:"captureDate"`
	DatePrecision string `json:"datePrecision"`
	DateEstimated bool   `json:"dateEstimated"`
}

func (d CaptureInfo) YearValue() int {
	if len(d.CaptureDate) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(d.CaptureDate[:4])
	return y
}
func yearCapture(y int, estimated bool) CaptureInfo {
	if y == 0 {
		return CaptureInfo{DatePrecision: "unknown"}
	}
	return CaptureInfo{fmt.Sprintf("%04d", y), "year", estimated}
}
func validateCapture(d CaptureInfo) error {
	if d.DatePrecision == "unknown" {
		if d.CaptureDate != "" {
			return errors.New("unknown dates must be empty")
		}
		return nil
	}
	layout := ""
	switch d.DatePrecision {
	case "year":
		layout = "2006"
	case "month":
		layout = "2006-01"
	case "day":
		layout = "2006-01-02"
	case "second":
		layout = "2006-01-02T15:04:05"
	default:
		return errors.New("choose unknown, year, month, day or second precision")
	}
	t, e := time.Parse(layout, d.CaptureDate)
	if d.DatePrecision == "second" && e != nil {
		t, e = time.Parse(time.RFC3339Nano, d.CaptureDate)
	}
	if e != nil || t.Year() < 1850 || t.Year() > time.Now().Year()+1 {
		return errors.New("enter a real capture date from 1850 through next year, matching its precision")
	}
	return nil
}
func validateDateRange(from, to string) error {
	for _, v := range []string{from, to} {
		if v != "" {
			if _, e := time.Parse("2006-01-02", v); e != nil {
				return errors.New("use valid YYYY-MM-DD date filters")
			}
		}
	}
	if from != "" && to != "" && from > to {
		return errors.New("the photo-date range ends before it starts")
	}
	return nil
}

var fullDateToken = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)[0-9]{2})[-_]?([01][0-9])[-_]?([0-3][0-9])(?:[^0-9]|$)`)
var monthDateToken = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)[0-9]{2})[-_]([01][0-9])(?:[^0-9]|$)`)

func pathCapture(s string, y int) CaptureInfo {
	for _, r := range []*regexp.Regexp{fullDateToken, monthDateToken} {
		m := r.FindStringSubmatch(s)
		if len(m) > 1 {
			v := strings.Join(m[1:], "-")
			p := "month"
			if len(m) == 4 {
				p = "day"
			}
			d := CaptureInfo{v, p, true}
			if validateCapture(d) == nil {
				return d
			}
		}
	}
	return yearCapture(y, true)
}

// The additive migration is transactional. No original columns or files are
// rewritten; older executables reject schema 2 rather than discarding precision.
func (l *Library) migrateDates() error {
	tx, e := beginWrite(context.Background(), l.DB)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var version int
	if e = tx.QueryRow("PRAGMA user_version").Scan(&version); e != nil {
		return e
	}
	if version < 2 {
		// Hold SQLite's reserved write lock while copying the untouched catalog.
		// Unique names avoid overwriting a backup retained from an interrupted upgrade.
		var count int
		if e = tx.QueryRow("SELECT count(*) FROM media").Scan(&count); e != nil {
			return e
		}
		if count > 0 {
			name := "catalog-before-capture-dates-" + strings.TrimPrefix(editTemporaryName(".sqlite"), "staging/edit-")
			source, e := l.Root.Open("catalog.sqlite")
			if e != nil {
				return e
			}
			backup, e := l.Root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				source.Close()
				return e
			}
			_, e = io.Copy(backup, source)
			source.Close()
			if e == nil {
				e = backup.Sync()
			}
			e = errors.Join(e, backup.Close())
			if e != nil {
				l.Root.Remove(name)
				return fmt.Errorf("catalog backup failed; upgrade was not applied: %w", e)
			}
		}

		for _, q := range []string{
			"ALTER TABLE media ADD COLUMN capture_date TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE media ADD COLUMN date_precision TEXT NOT NULL DEFAULT 'unknown'",
			"ALTER TABLE media ADD COLUMN date_estimated INTEGER NOT NULL DEFAULT 0",
			"ALTER TABLE media ADD COLUMN date_refreshed INTEGER NOT NULL DEFAULT 0",
			"UPDATE media SET capture_date=printf('%04d',year),date_precision='year',date_estimated=CASE WHEN instr(date_source,'estimated')>0 THEN 1 ELSE 0 END WHERE year>=1850",
			"CREATE INDEX media_capture_date ON media(capture_date)",
			"CREATE TABLE print_collections(id TEXT PRIMARY KEY,options TEXT NOT NULL)",
			"PRAGMA user_version=2",
		} {
			if _, e = tx.Exec(q); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}

type DateChange struct {
	IDs []string `json:"ids"`
	CaptureInfo
}

func (l *Library) ChangeCapture(ctx context.Context, u DateChange) error {
	if len(u.IDs) < 1 || len(u.IDs) > 500 {
		return errors.New("select 1 to 500 memories")
	}
	if e := validateCapture(u.CaptureInfo); e != nil {
		return e
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return e
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	for _, id := range u.IDs {
		if seen[id] {
			return errors.New("select distinct memories")
		}
		seen[id] = true
		r, e := tx.Exec("UPDATE media SET capture_date=?,date_precision=?,date_estimated=?,date_source='user',year=?,date_refreshed=1 WHERE id=?", u.CaptureDate, u.DatePrecision, u.DateEstimated, u.YearValue(), id)
		if e != nil {
			return e
		}
		n, _ := r.RowsAffected()
		if n != 1 {
			return errors.New("a selected memory no longer exists")
		}
	}
	return tx.Commit()
}

// Refresh only reads managed copies. A checkpoint is committed per item. Manual
// dates and edited copies are never inferred again; cancelled work can resume.
func (l *Library) RefreshCaptureDates(ctx context.Context, report func(Progress)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return e
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	p := Progress{Kind: "dates", Running: true, Message: "Reading capture dates from managed copies"}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	publish, finish := l.progressPublisher(p, cancel, report)
	defer func() { p.Running = false; publish(p); finish() }()
	_ = l.Root.Remove("cancel-import")
	var total int
	if e := l.DB.QueryRow("SELECT count(*) FROM media WHERE date_refreshed=0 AND date_source NOT IN ('user','year tag removed','edited copy')").Scan(&total); e != nil {
		return e
	}
	p.Total = total
	last := ""
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		rows, e := l.DB.Query("SELECT "+columns+" FROM media WHERE id>? AND date_refreshed=0 AND date_source NOT IN ('user','year tag removed','edited copy') ORDER BY id LIMIT 50", last)
		if e != nil {
			return e
		}
		items := []Item{}
		for rows.Next() {
			i, e := scanItem(rows)
			if e != nil {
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
		if len(items) == 0 {
			break
		}
		for _, i := range items {
			if e = ctx.Err(); e != nil {
				return e
			}
			last = i.ID
			p.Scanned++
			if e = l.checkDeletionPath(i.Path); e != nil {
				p.Errors++
				publish(p)
				continue
			}
			f, e := l.Root.Open(i.Path)
			if e != nil {
				p.Errors++
				publish(p)
				continue
			}
			st, e := f.Stat()
			if e != nil {
				f.Close()
				p.Errors++
				publish(p)
				continue
			}
			// Name is the original basename. Managed folders may have been moved, so do
			// not infer new folder dates or use managed-file copy time as capture evidence.
			d, source := DetectCapture(f, i.Name, i.Kind, st.ModTime())
			f.Close()
			if !d.DateEstimated || strings.HasPrefix(source, "filename") {
				_, e = l.DB.ExecContext(ctx, "UPDATE media SET capture_date=?,date_precision=?,date_estimated=?,year=?,date_source=?,date_refreshed=1 WHERE id=?", d.CaptureDate, d.DatePrecision, d.DateEstimated, d.YearValue(), source, i.ID)
			} else {
				_, e = l.DB.ExecContext(ctx, "UPDATE media SET date_refreshed=1 WHERE id=?", i.ID)
			}
			if e != nil {
				return e
			}
			publish(p)
		}
	}
	p.Running = false
	p.Message = fmt.Sprintf("Capture dates refreshed: %d memories, %d unreadable (resume to retry)", p.Scanned, p.Errors)
	publish(p)
	return nil
}
