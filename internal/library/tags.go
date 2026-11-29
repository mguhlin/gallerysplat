package library

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

type TagChange struct {
	IDs    []string `json:"ids"`
	Kind   string   `json:"kind"`
	Tags   []string `json:"tags"`
	Remove bool     `json:"remove"`
}

type tagPlan struct {
	people, custom []string
	year           int
}

func yearTag(value string) (int, bool) {
	year, e := strconv.Atoi(value)
	return year, e == nil && len(value) == 4 && year >= 1850 && year <= time.Now().Year()+1
}

// Automatic routing uses only this library's configured/observed names. It does
// not infer identity from pixels or introduce names into a distributed build.
func (l *Library) planTags(kind string, tags []string) (tagPlan, error) {
	plan := tagPlan{}
	switch kind {
	case "person":
		plan.people = tags
		return plan, nil
	case "tag":
		plan.custom = tags
		return plan, nil
	case "year":
		if len(tags) != 1 {
			return plan, errors.New("set one year tag at a time")
		}
		year, ok := yearTag(tags[0])
		if !ok {
			return plan, errors.New("enter a valid four-digit year")
		}
		plan.year = year
		return plan, nil
	case "auto":
	default:
		return plan, errors.New("choose Automatic, People, Year or a custom tag")
	}
	known := l.NameHints()
	rows, e := l.DB.Query("SELECT value FROM (SELECT value FROM media,json_each(media.people) UNION SELECT value FROM media,json_each(media.suggested)) LIMIT 4096")
	if e != nil {
		return plan, e
	}
	for rows.Next() {
		var name string
		if e = rows.Scan(&name); e != nil {
			rows.Close()
			return plan, e
		}
		known = append(known, name)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return plan, e
	}
	for _, tag := range tags {
		if year, ok := yearTag(tag); ok {
			if plan.year != 0 && plan.year != year {
				return plan, errors.New("set one year tag at a time")
			}
			plan.year = year
			continue
		}
		name := ""
		for _, candidate := range known {
			if strings.EqualFold(tag, candidate) {
				name = candidate
				break
			}
		}
		if name != "" {
			plan.people = append(plan.people, name)
		} else {
			plan.custom = append(plan.custom, tag)
		}
	}
	return plan, nil
}

func changeTagValues(current, values []string, remove bool) ([]string, error) {
	if len(values) == 0 {
		return current, nil
	}
	if !remove {
		return cleanLabels(append(append([]string{}, current...), values...))
	}
	next := []string{}
	for _, value := range current {
		drop := false
		for _, tag := range values {
			if strings.EqualFold(value, tag) {
				drop = true
				break
			}
		}
		if !drop {
			next = append(next, value)
		}
	}
	return next, nil
}

func (l *Library) ChangeTags(ctx context.Context, u TagChange) error {
	if len(u.IDs) < 1 || len(u.IDs) > 500 {
		return errors.New("select 1 to 500 memories")
	}
	tags, e := cleanLabels(u.Tags)
	if e != nil {
		return e
	}
	if len(tags) == 0 {
		return errors.New("enter at least one tag")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e = lockWriter(l.writer); e != nil {
		return errors.New("another library operation is writing")
	}
	defer unlockWriter(l.writer)
	if e = l.checkPendingDeletions(); e != nil {
		return e
	}
	plan, e := l.planTags(u.Kind, tags)
	if e != nil {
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
		i, e := scanItem(tx.QueryRow("SELECT "+columns+" FROM media WHERE id=?", id))
		if e != nil {
			return e
		}
		people, labels, g := i.People, i.Labels, i.Suggested
		y, ds := i.Year, i.DateSource
		if len(plan.people) > 0 {
			people, e = changeTagValues(people, plan.people, u.Remove)
			if e != nil {
				return e
			}
			g = []string{}
			// Correct older copies of the same name saved as a custom tag when the user
			// now explicitly identifies that person; preserve all unrelated custom tags.
			if !u.Remove {
				labels, e = changeTagValues(labels, plan.people, true)
				if e != nil {
					return e
				}
			}
			if _, e = tx.Exec("INSERT OR IGNORE INTO people_reviewed(media_id) VALUES(?)", id); e != nil {
				return e
			}
		}
		labels, e = changeTagValues(labels, plan.custom, u.Remove)
		if e != nil {
			return e
		}
		if plan.year != 0 {
			if !u.Remove && y != plan.year {
				y = plan.year
				ds = "user"
				i.CaptureInfo = yearCapture(y, false)
			} else if u.Remove && y == plan.year {
				y = 0
				ds = "year tag removed"
				i.CaptureInfo = CaptureInfo{DatePrecision: "unknown"}
			}
		}
		if len(people) > 0 {
			g = []string{}
		}
		if _, e = tx.Exec("UPDATE media SET people=?,labels=?,suggested=?,year=?,date_source=?,capture_date=?,date_precision=?,date_estimated=? WHERE id=?", encoded(people), encoded(labels), encoded(g), y, ds, i.CaptureDate, i.DatePrecision, i.DateEstimated, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
