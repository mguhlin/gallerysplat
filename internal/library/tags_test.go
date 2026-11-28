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

func TestAutomaticPeopleTagsLeaveClassificationQueue(t *testing.T) {
	l := openTest(t)
	src := t.TempDir()
	photo(t, src, "2020/photo.jpg", color.RGBA{R: 160, A: 255})
	ctx := context.Background()
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	if e := l.SetNameHints([]string{"Example Person"}); e != nil {
		t.Fatal(e)
	}
	p, _ := l.List(Filter{})
	id := p.Items[0].ID
	path := p.Items[0].Path
	// Reproduce a person name accidentally stored as a custom tag.
	if e := l.ChangeTags(ctx, TagChange{IDs: []string{id}, Kind: "tag", Tags: []string{"Example Person", "Holiday"}}); e != nil {
		t.Fatal(e)
	}
	queue, _ := l.List(Filter{Review: "unclassified"})
	if queue.Total != 1 {
		t.Fatal("custom tags do not confirm a person")
	}
	if e := l.ChangeTags(ctx, TagChange{IDs: []string{id}, Kind: "auto", Tags: []string{"example person", "2022", "Work"}}); e != nil {
		t.Fatal(e)
	}
	i, e := l.Get(id)
	if e != nil || len(i.People) != 1 || i.People[0] != "Example Person" || i.Year != 2022 || i.Path != path {
		t.Fatal(i, e)
	}
	if len(i.Labels) != 2 || i.Labels[0] != "Holiday" || i.Labels[1] != "Work" {
		t.Fatal("lost unrelated tags or retained the duplicate custom name", i.Labels)
	}
	queue, e = l.List(Filter{Review: "unclassified"})
	if e != nil || queue.Total != 0 {
		t.Fatal("person still in review queue", queue, e)
	}
	stats, e := l.Stats()
	if e != nil || stats.Review != 0 || stats.People["Example Person"] != 1 || stats.Labels["Example Person"] != 0 {
		t.Fatal(stats, e)
	}
	// Explicit custom selection remains possible; automatic routing is not a
	// guess that every string is a person's name.
	if e = l.ChangeTags(ctx, TagChange{IDs: []string{id}, Kind: "tag", Tags: []string{"Example Person"}}); e != nil {
		t.Fatal(e)
	}
	i, _ = l.Get(id)
	if len(i.Labels) != 3 {
		t.Fatal("explicit custom tag was not retained")
	}
	before := i
	if e = l.ChangeTags(ctx, TagChange{IDs: []string{id}, Kind: "auto", Tags: []string{"2023", "2024"}}); e == nil {
		t.Fatal("ambiguous year tags accepted")
	}
	i, _ = l.Get(id)
	if i.Year != before.Year {
		t.Fatal("invalid request changed year")
	}
}
