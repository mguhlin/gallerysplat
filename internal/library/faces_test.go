package library

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func syntheticFace(axis int) detectedFace {
	v := make([]float64, 128)
	v[axis] = 1
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 112, 112)), nil)
	return detectedFace{Vector: v, Crop: b.Bytes()}
}
func TestFaceGroupsRemainSuggestionsUntilNamed(t *testing.T) {
	l := openTest(t)
	ctx := context.Background()
	src := t.TempDir()
	for n, c := range []color.RGBA{{R: 220, A: 255}, {G: 220, A: 255}, {B: 220, A: 255}, {R: 110, G: 80, A: 255}} {
		photo(t, src, filepath.Join("2020", string(rune('a'+n))+".jpg"), c)
	}
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	items, e := l.List(Filter{})
	if e != nil {
		t.Fatal(e)
	}
	db, e := l.faceStore(true)
	if e != nil {
		t.Fatal(e)
	}
	groups := []facePrototype{}
	for n := 0; n < 3; n++ {
		axis := 0
		if n == 2 {
			axis = 1
		}
		if e = saveFaceResult(ctx, db, items.Items[n].ID, []detectedFace{syntheticFace(axis)}, &groups); e != nil {
			t.Fatal(e)
		}
	}
	list, e := l.FaceGroups(0)
	if e != nil || len(list) != 2 || list[0].Memories != 2 {
		t.Fatal(list, e)
	}
	group := list[0]
	i, _ := l.Get(items.Items[0].ID)
	if len(i.People) != 0 {
		t.Fatal("analysis must not silently identify people")
	}
	if e = l.Update(Update{IDs: []string{i.ID}, People: []string{"ExampleThree"}, Labels: []string{"Family"}, Mode: "add"}); e != nil {
		t.Fatal(e)
	}
	saved, e := l.ApplyFaceGroup(ctx, group.ID, "ExampleOne")
	if e != nil || saved != 2 {
		t.Fatal(saved, e)
	}
	i, _ = l.Get(i.ID)
	b, _ := json.Marshal(i.People)
	if !bytes.Contains(b, []byte("ExampleOne")) || !bytes.Contains(b, []byte("ExampleThree")) || len(i.Labels) != 1 {
		t.Fatal("name replaced existing classification", i)
	}
	if e = saveFaceResult(ctx, db, items.Items[3].ID, []detectedFace{syntheticFace(0)}, &groups); e != nil {
		t.Fatal(e)
	}
	i, _ = l.Get(items.Items[3].ID)
	if len(i.People) != 0 {
		t.Fatal("future matches need explicit confirmation")
	}
	list, _ = l.FaceGroups(0)
	var pending int
	for _, g := range list {
		if g.ID == group.ID {
			pending = g.Pending
		}
	}
	if pending != 1 {
		t.Fatal("new match not flagged for confirmation", pending)
	}
	matches, e := l.FaceMatches(group.ID, 0)
	if e != nil || len(matches) != 3 {
		t.Fatal(matches, e)
	}
	if e = l.SeparateFace(ctx, matches[0].ID); e != nil {
		t.Fatal(e)
	}
	matches, _ = l.FaceMatches(group.ID, 0)
	if len(matches) != 2 {
		t.Fatal("incorrect face not separated")
	}
	if e = l.ClearFaceAnalysis(ctx); e != nil {
		t.Fatal(e)
	}
	list, e = l.FaceGroups(0)
	if e != nil || len(list) != 0 {
		t.Fatal(list, e)
	}
	i, _ = l.Get(items.Items[0].ID)
	if len(i.People) != 2 {
		t.Fatal("clearing derived analysis removed confirmed labels")
	}
	if _, e = l.Root.Stat(i.Path); e != nil {
		t.Fatal("original managed media changed")
	}
}
func TestFaceResultBoundsAndRollback(t *testing.T) {
	l := openTest(t)
	db, e := l.faceStore(true)
	if e != nil {
		t.Fatal(e)
	}
	groups := []facePrototype{}
	bad := syntheticFace(0)
	bad.Crop = []byte("not a jpeg")
	if e = saveFaceResult(context.Background(), db, "test", []detectedFace{bad}, &groups); e == nil {
		t.Fatal("bad crop accepted")
	}
	var count int
	_ = db.QueryRow("SELECT count(*) FROM faces").Scan(&count)
	if count != 0 || len(groups) != 0 {
		t.Fatal("failed result changed groups")
	}
	bad = syntheticFace(0)
	bad.Vector[0] = 1e99
	if _, e = normalVector(bad.Vector); e == nil {
		t.Fatal("unbounded embedding accepted")
	}
	if _, e = l.FaceCrop("../not-an-id"); e == nil {
		t.Fatal("arbitrary face path accepted")
	}
}
func TestInstalledOfflineFaceWorker(t *testing.T) {
	imagePath := os.Getenv("GALLERYSPLAT_FACE_TEST_IMAGE")
	if imagePath == "" {
		t.Skip("optional installed-model integration fixture not selected")
	}
	l := openTest(t)
	src := t.TempDir()
	b, e := os.ReadFile(imagePath)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(src, "portrait.jpg"), b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = l.Import(context.Background(), src, nil); e != nil {
		t.Fatal(e)
	}
	if e = l.AnalyzeFaces(context.Background(), nil); e != nil {
		t.Fatal(e)
	}
	s, e := l.FaceStatus()
	if e != nil || s.Faces < 1 || s.Scanned != 1 {
		t.Fatal("real models did not detect the fixture face", s, e)
	}
	if e = l.AnalyzeFaces(context.Background(), nil); e != nil {
		t.Fatal(e)
	}
	again, _ := l.FaceStatus()
	if again.Faces != s.Faces {
		t.Fatal("resuming duplicated analyzed faces")
	}
}
