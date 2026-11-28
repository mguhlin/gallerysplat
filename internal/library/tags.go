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

func (l *Library) ChangeTags(ctx context.Context, u TagChange) error {
	if len(u.IDs) < 1 || len(u.IDs) > 500 {
		return errors.New("select 1 to 500 memories")
	}
	if u.Kind != "person" && u.Kind != "year" && u.Kind != "tag" {
		return errors.New("choose People, Year or a custom tag")
	}
	tags, e := cleanLabels(u.Tags)
	if e != nil {
		return e
	}
	if len(tags) == 0 {
		return errors.New("enter at least one tag")
	}
	year := 0
	if u.Kind == "year" {
		if len(tags) != 1 {
			return errors.New("set one year tag at a time")
		}
		year, e = strconv.Atoi(tags[0])
		if e != nil || year < 1850 || year > time.Now().Year()+1 {
			return errors.New("enter a valid four-digit year")
		}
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
		change := func(current []string) ([]string, error) {
			if !u.Remove {
				return cleanLabels(append(append([]string{}, current...), tags...))
			}
			next := []string{}
			for _, value := range current {
				drop := false
				for _, tag := range tags {
					if strings.EqualFold(value, tag) {
						drop = true
					}
				}
				if !drop {
					next = append(next, value)
				}
			}
			return next, nil
		}
		switch u.Kind {
		case "person":
			people, e = change(people)
			if e != nil {
				return e
			}
			g = []string{}
			if _, e = tx.Exec("INSERT OR IGNORE INTO people_reviewed(media_id) VALUES(?)", id); e != nil {
				return e
			}
		case "year":
			if !u.Remove {
				y = year
				ds = "user"
			} else if y == year {
				y = 0
				ds = "year tag removed"
			}
		case "tag":
			labels, e = change(labels)
			if e != nil {
				return e
			}
		}
		if len(people) > 0 {
			g = []string{}
		}
		if _, e = tx.Exec("UPDATE media SET people=?,labels=?,suggested=?,year=?,date_source=? WHERE id=?", encoded(people), encoded(labels), encoded(g), y, ds, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
