package library

import (
	"context"
	"image/color"
	"testing"
)

func TestTagsOrganizeWithoutMovingFiles(t *testing.T) {
	l := openTest(t)
	src := t.TempDir()
	photo(t, src, "ExampleOne/2020/photo.jpg", color.RGBA{R: 180, A: 255})
	ctx := context.Background()
	_ = l.SetNameHints([]string{"ExampleOne"})
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	p, _ := l.List(Filter{})
	id := p.Items[0].ID
	path := p.Items[0].Path
	for _, u := range []TagChange{{IDs: []string{id}, Kind: "person", Tags: []string{"ExampleTwo"}}, {IDs: []string{id}, Kind: "tag", Tags: []string{"Family", "Vacation"}}, {IDs: []string{id}, Kind: "year", Tags: []string{"1999"}}} {
		if e := l.ChangeTags(ctx, u); e != nil {
			t.Fatal(e)
		}
	}
	i, e := l.Get(id)
	if e != nil || i.Path != path || i.Year != 1999 || len(i.People) != 1 || len(i.Labels) != 2 || len(i.Suggested) != 0 {
		t.Fatal(i, e)
	}
	for _, filter := range []Filter{{Label: "Family"}, {Person: "ExampleTwo"}, {Year: 1999}} {
		p, e := l.List(filter)
		if e != nil || p.Total != 1 {
			t.Fatal(filter, p, e)
		}
	}
	stats, e := l.Stats()
	if e != nil || stats.Labels["Family"] != 1 || stats.Years["1999"] != 1 {
		t.Fatal(stats, e)
	}
	for _, u := range []TagChange{{IDs: []string{id}, Kind: "person", Tags: []string{"ExampleTwo"}, Remove: true}, {IDs: []string{id}, Kind: "tag", Tags: []string{"Family"}, Remove: true}, {IDs: []string{id}, Kind: "year", Tags: []string{"1999"}, Remove: true}} {
		if e := l.ChangeTags(ctx, u); e != nil {
			t.Fatal(e)
		}
	}
	i, e = l.Get(id)
	if e != nil || i.Path != path || i.Year != 0 || len(i.People) != 0 || len(i.Labels) != 1 || i.Labels[0] != "Vacation" {
		t.Fatal("unrelated tags or path changed", i, e)
	}
	if _, e = l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	i, e = l.Get(id)
	if e != nil || len(i.Suggested) != 0 || i.Year != 0 {
		t.Fatal("import undid manual tag removal", i, e)
	}
	if p, e = l.List(Filter{Year: -1}); e != nil || p.Total != 1 {
		t.Fatal("unassigned year view", p, e)
	}
	if e = l.ChangeTags(ctx, TagChange{IDs: []string{id, "missing"}, Kind: "tag", Tags: []string{"Must roll back"}}); e == nil {
		t.Fatal("invalid selection accepted")
	}
	i, _ = l.Get(id)
	if len(i.Labels) != 1 {
		t.Fatal("failed bulk tag change was partial", i)
	}
}
