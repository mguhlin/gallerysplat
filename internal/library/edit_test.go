package library

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhotoEditCreatesCopyAndGalleryOmitsPrivateMetadata(t *testing.T) {
	l := openTest(t)
	ctx := context.Background()
	src := t.TempDir()
	originalPath := photo(t, src, "Private-source-folder/2020/original.jpg", color.RGBA{R: 200, A: 255})
	before, _ := os.ReadFile(originalPath)
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	p, _ := l.List(Filter{})
	original := p.Items[0]
	if e := l.Update(Update{IDs: []string{original.ID}, People: []string{"Private person"}, Labels: []string{"Private label"}}); e != nil {
		t.Fatal(e)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 20, 12))
	img.SetNRGBA(5, 5, color.NRGBA{R: 150, G: 10, A: 100})
	var encoded bytes.Buffer
	_ = png.Encode(&encoded, img)
	edited, e := l.SavePhotoEdit(ctx, original.ID, "Edited copy.png", bytes.NewReader(encoded.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	if edited.ID == original.ID || edited.Kind != "photo" || edited.Year != 2020 || len(edited.People) != 1 || edited.People[0] != "Private person" {
		t.Fatal(edited)
	}
	f, e := l.Root.Open(edited.Path)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := png.Decode(f)
	f.Close()
	if e != nil || decoded.Bounds().Dx() != 20 || decoded.Bounds().Dy() != 12 {
		t.Fatal(e)
	}
	if _, _, _, a := decoded.At(5, 5).RGBA(); a == 0 || a == 65535 {
		t.Fatal("alpha was lost")
	}
	if got, _ := os.ReadFile(originalPath); !bytes.Equal(got, before) {
		t.Fatal("source modified")
	}
	if _, e = l.SavePhotoEdit(ctx, original.ID, "Edited again.png", bytes.NewReader(encoded.Bytes())); e != nil {
		t.Fatal("content dedup", e)
	}
	if all, _ := l.List(Filter{}); all.Total != 2 {
		t.Fatal("duplicate edit created another file")
	}
	for _, bad := range []string{"not png", "<svg onload=alert(1)>"} {
		if _, e = l.SavePhotoEdit(ctx, original.ID, "bad.png", strings.NewReader(bad)); e == nil {
			t.Fatal("invalid pixels accepted")
		}
	}
	archive := filepath.Join(t.TempDir(), "gallery.zip")
	opts := GalleryOptions{Title: "A <special> gallery", Type: "Work", SlideSeconds: 7, Autoplay: true, Loop: true, Entries: []GalleryEntry{{original.ID, "First <photo>", "Caption </script><script>alert(1)</script>"}, {edited.ID, "Second", ""}}}
	if e = l.ExportGallery(ctx, opts, archive); e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(archive)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.Contains(f.Name, "catalog") || strings.Contains(f.Name, original.ID) || strings.Contains(f.Name, "Private") {
			t.Fatal("private filename", f.Name)
		}
		r, _ := f.Open()
		b := new(bytes.Buffer)
		_, _ = b.ReadFrom(r)
		r.Close()
		if f.Name == "index.html" {
			s := b.String()
			for _, private := range []string{"Private person", "Private label", "Private-source-folder", originalPath, original.ID, "Caption </script><script>"} {
				if strings.Contains(s, private) {
					t.Fatal("private metadata or unsafe script", private)
				}
			}
			if !strings.Contains(s, `"slideSeconds":7`) || !strings.Contains(s, `"autoplay":true`) {
				t.Fatal("slideshow settings missing")
			}
		}
	}
	if e = l.ExportGallery(ctx, opts, archive); e == nil {
		t.Fatal("overwrote existing export")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	partial := filepath.Join(t.TempDir(), "cancelled.zip")
	if e = l.ExportGallery(cancelled, opts, partial); e == nil {
		t.Fatal("cancel ignored")
	}
	if _, e = os.Stat(partial); !os.IsNotExist(e) {
		t.Fatal("partial export retained", e)
	}
}

func TestVideoEditsKeepSourceAndProduceExpectedDurations(t *testing.T) {
	if helper("ffmpeg") == "" || helper("ffprobe") == "" {
		t.Skip("local FFmpeg required")
	}
	l := openTest(t)
	src := t.TempDir()
	path := filepath.Join(src, "clip.mp4")
	cmd := exec.Command(helper("ffmpeg"), "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x120:rate=10:duration=4", "-f", "lavfi", "-i", "sine=frequency=550:duration=4", "-c:v", "libx264", "-threads", "1", "-c:a", "aac", "-shortest", path)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	before, _ := os.ReadFile(path)
	ctx := context.Background()
	if _, e := l.Import(ctx, src, nil); e != nil {
		t.Fatal(e)
	}
	p, _ := l.List(Filter{})
	id := p.Items[0].ID
	for _, mode := range []string{"trim", "cut", "split"} {
		start, end := 1.0, 3.0
		if mode == "split" {
			start = 2
		}
		out, e := l.EditVideo(ctx, VideoEdit{ID: id, Mode: mode, Start: start, End: end})
		if e != nil {
			t.Fatal(mode, e)
		}
		want := 1
		if mode == "split" {
			want = 2
		}
		if len(out) != want {
			t.Fatal(mode, len(out))
		}
		for _, i := range out {
			d, e := l.VideoInfo(ctx, i.ID)
			if e != nil || !d.Audio || math.Abs(d.Duration-2) > .35 {
				t.Fatal(mode, d, e)
			}
		}
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, before) {
		t.Fatal("source video modified")
	}
	for _, v := range []VideoEdit{{Mode: "cut", Start: 0, End: 4}, {Mode: "trim", Start: 3, End: 1}, {Mode: "split", Start: 0}, {Mode: "unknown", Start: 1, End: 3}, {Mode: "trim", Start: math.NaN(), End: 2}} {
		if _, e := videoRanges(v, 4); e == nil {
			t.Fatal("invalid range accepted", v)
		}
	}
}

func TestBackgroundAssetsRejectUnknownMembers(t *testing.T) {
	for _, name := range []string{"../../catalog.sqlite", "model.onnx", "/etc/passwd"} {
		if f, e := BackgroundAsset(name); e == nil {
			f.Close()
			t.Fatal("arbitrary model member accepted")
		}
	}
}
