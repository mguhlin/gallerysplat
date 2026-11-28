package library

import (
	"context"
	"strings"
)

// Showcase returns at most 24 memories, balancing managed album folders before
// taking another item from any one album. A fixed seed yields a fixed order and
// resizing only changes the prefix. Hash IDs provide a cheap deterministic mix;
// no original media or thumbnails are opened to select a cover.
func (l *Library) Showcase(ctx context.Context, limit, seed int) (Page, error) {
	if limit < 1 {
		limit = 12
	}
	if limit > 24 {
		limit = 24
	}
	shift := (seed%64 + 64) % 64
	result := Page{Items: []Item{}}
	if err := l.DB.QueryRowContext(ctx, "SELECT count(*) FROM media").Scan(&result.Total); err != nil {
		return result, err
	}
	fields := "m." + strings.ReplaceAll(columns, ",", ",m.")
	rows, err := l.DB.QueryContext(ctx, `WITH ranked AS (
 SELECT id, row_number() OVER (
 PARTITION BY rtrim(replace(path,char(92),'/'),replace(replace(path,char(92),'/'),'/',''))
 ORDER BY CASE WHEN kind='photo' THEN 0 ELSE 1 END, substr(id,?+1)||substr(id,1,?),id
 ) AS album_rank FROM media
 ), chosen AS (
 SELECT id,album_rank FROM ranked ORDER BY album_rank,substr(id,?+1)||substr(id,1,?),id LIMIT ?
 ) SELECT `+fields+` FROM chosen c JOIN media m ON m.id=c.id
 ORDER BY c.album_rank,substr(m.id,?+1)||substr(m.id,1,?),m.id`, shift, shift, shift, shift, limit, shift, shift)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}
