package library

import (
	"archive/zip"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/disintegration/imaging"
	"html/template"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"strings"
	"unicode/utf8"
)

//go:embed galleryassets/*
var galleryAssets embed.FS

type GalleryEntry struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Caption string `json:"caption"`
}
type GalleryOptions struct {
	SlideSeconds int            `json:"slideSeconds"`
	Autoplay     bool           `json:"autoplay"`
	Loop         bool           `json:"loop"`
	Title        string         `json:"title"`
	Type         string         `json:"type"`
	Entries      []GalleryEntry `json:"entries"`
}
type galleryPhoto struct {
	Title   string `json:"title"`
	Caption string `json:"caption"`
	Image   string `json:"image"`
	Thumb   string `json:"thumb"`
}

func ValidateGallery(o GalleryOptions) error {
	if o.SlideSeconds < 1 || o.SlideSeconds > 3600 {
		return errors.New("slideshow timing must be 1 to 3600 seconds")
	}
	if strings.TrimSpace(o.Title) == "" || utf8.RuneCountInString(o.Title) > 160 {
		return errors.New("give the gallery a title of 1 to 160 characters")
	}
	if strings.TrimSpace(o.Type) == "" || utf8.RuneCountInString(o.Type) > 40 {
		return errors.New("choose an album type of up to 40 characters")
	}
	if len(o.Entries) < 1 || len(o.Entries) > 500 {
		return errors.New("select 1 to 500 photos")
	}
	seen := map[string]bool{}
	for _, e := range o.Entries {
		if len(e.ID) != 64 || strings.Trim(e.ID, "0123456789abcdef") != "" || seen[e.ID] {
			return errors.New("select distinct valid photos")
		}
		seen[e.ID] = true
		if utf8.RuneCountInString(e.Title) > 160 || utf8.RuneCountInString(e.Caption) > 2000 {
			return errors.New("photo titles allow 160 characters; captions allow 2000")
		}
	}
	return nil
}

// ExportGallery writes an offline website ZIP, only to an OS-selected new file.
// No catalog, source paths, face labels, EXIF or app code is exported.
func (l *Library) ExportGallery(ctx context.Context, o GalleryOptions, destination string) error {
	if e := ValidateGallery(o); e != nil {
		return e
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return errors.New("finish the current library write before exporting")
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	l.contentMu.RLock()
	defer l.contentMu.RUnlock()
	for _, entry := range o.Entries {
		i, e := l.Get(entry.ID)
		if e != nil {
			return e
		}
		if i.Kind != "photo" {
			return errors.New("standalone photo galleries require a selection of photos; filter Photos before selecting")
		}
	}
	out, e := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("choose a new ZIP filename: %w", e)
	}
	complete := false
	defer func() {
		out.Close()
		if !complete {
			_ = os.Remove(destination)
		}
	}()
	z := zip.NewWriter(out)
	defer z.Close()
	add := func(name string, b []byte) error {
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	}
	photos := []galleryPhoto{}
	for n, entry := range o.Entries {
		if e = ctx.Err(); e != nil {
			return e
		}
		done, err := photoSlot(ctx)
		if err != nil {
			return err
		}
		img, _, err := l.photoForEditing(ctx, entry.ID)
		if err != nil {
			done()
			return fmt.Errorf("photo %d could not be exported: %w", n+1, err)
		}
		full := fmt.Sprintf("media/photo-%03d.jpg", n+1)
		thumb := fmt.Sprintf("media/thumb-%03d.jpg", n+1)
		for _, asset := range []struct {
			name string
			size int
		}{{full, 2048}, {thumb, 320}} {
			w, err := z.Create(asset.name)
			if err != nil {
				done()
				return err
			}
			// Shared galleries use JPEG viewing copies; alpha is flattened on white.
			resized := imaging.Fit(img, asset.size, asset.size, imaging.Lanczos)
			background := imaging.New(resized.Bounds().Dx(), resized.Bounds().Dy(), imageWhite)
			resized = imaging.Overlay(background, resized, imageOrigin, 1)
			if err = jpeg.Encode(w, resized, &jpeg.Options{Quality: 90}); err != nil {
				done()
				return err
			}
		}
		done()
		title := strings.TrimSpace(entry.Title)
		if title == "" {
			title = fmt.Sprintf("Photo %d", n+1)
		}
		photos = append(photos, galleryPhoto{title, entry.Caption, full, thumb})
	}
	data, e := json.Marshal(struct {
		Title        string         `json:"title"`
		Type         string         `json:"type"`
		SlideSeconds int            `json:"slideSeconds"`
		Autoplay     bool           `json:"autoplay"`
		Loop         bool           `json:"loop"`
		Photos       []galleryPhoto `json:"photos"`
	}{o.Title, o.Type, max(1, o.SlideSeconds), o.Autoplay, o.Loop, photos})
	if e != nil {
		return e
	}
	htmlBytes, e := galleryAssets.ReadFile("galleryassets/index.html")
	if e != nil {
		return e
	}
	tmpl, e := template.New("gallery").Parse(string(htmlBytes))
	if e != nil {
		return e
	}
	var html bytes.Buffer
	if e = tmpl.Execute(&html, struct {
		Title string
		Data  template.JS
	}{o.Title, template.JS(data)}); e != nil {
		return e
	}
	if e = add("index.html", html.Bytes()); e != nil {
		return e
	}
	for _, name := range []string{"gallery.css", "gallery.js"} {
		b, err := galleryAssets.ReadFile("galleryassets/" + name)
		if err != nil {
			return err
		}
		if e = add(name, b); e != nil {
			return e
		}
	}
	if e = add("READ-ME.txt", []byte("Extract this whole ZIP, then open index.html. Keep the media folder beside it.\nThis gallery works offline and can also be hosted as a static website.\nThe album type is a display label, not an access restriction. Anyone with the files can view them.\nPhoto copies are resized to 2048 pixels and stripped of source metadata.\n")); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	if e = out.Sync(); e != nil {
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	complete = true
	return nil
}

var imageWhite = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
var imageOrigin = image.Point{}
