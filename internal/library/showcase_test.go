package library

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestShowcaseIsBoundedStableAndBalancesAlbums(t *testing.T) {
	l := openTest(t)
	ctx := context.Background()
	tx, err := l.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for album := 0; album < 10; album++ {
		for n := 0; n < 70; n++ {
			id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d/%d", album, n))))
			// Files deliberately do not exist: selecting the preview may only read the catalog.
			path := fmt.Sprintf("media/2020/Album %d/%d.jpg", album, n)
			kind := "photo"
			if n == 0 {
				kind = "video"
			}
			if _, err = tx.Exec("INSERT INTO media(id,name,path,kind,year,date_source,size) VALUES(?,?,?,?,2020,'test',1)", id, "Memory", path, kind); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	first, err := l.Showcase(ctx, 9, 100)
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 700 || len(first.Items) != 9 {
		t.Fatalf("unbounded/incorrect preview: %+v", first)
	}
	albums := map[string]bool{}
	for _, i := range first.Items {
		album := i.Path[:strings.LastIndex(i.Path, "/")]
		if albums[album] {
			t.Fatal("large album crowded out another album")
		}
		albums[album] = true
		if i.Kind != "photo" {
			t.Fatal("photo covers should precede videos in each album")
		}
	}
	again, err := l.Showcase(ctx, 9, 100)
	if err != nil || !reflect.DeepEqual(first, again) {
		t.Fatal("same seed changed selection", err)
	}
	larger, err := l.Showcase(ctx, 12, 100)
	if err != nil || !reflect.DeepEqual(larger.Items[:9], first.Items) {
		t.Fatal("resizing should retain the same prefix", err)
	}
	rotated, err := l.Showcase(ctx, 9, 101)
	if err != nil || reflect.DeepEqual(rotated.Items, first.Items) {
		t.Fatal("periodic selection did not change", err)
	}
	bounded, err := l.Showcase(ctx, 100000, -100)
	if err != nil || len(bounded.Items) != 24 {
		t.Fatal("preview exceeded the server limit", len(bounded.Items), err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = l.Showcase(canceled, 9, 1); err == nil {
		t.Fatal("cancelled preview continued")
	}
}
func TestShowcaseEmptyLibrary(t *testing.T) {
	l := openTest(t)
	p, e := l.Showcase(context.Background(), 0, 0)
	if e != nil || p.Total != 0 || p.Items == nil || len(p.Items) != 0 {
		t.Fatal(p, e)
	}
}
