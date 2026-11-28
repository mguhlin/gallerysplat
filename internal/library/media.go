package library

import (
	"context"
	"errors"
	"fmt"
	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
	"image"
	"image/jpeg"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var thumbLocks [32]sync.Mutex
var thumbnailSlots = make(chan struct{}, 2)

func (l *Library) Thumbnail(ctx context.Context, id string) (string, error) {
	l.contentMu.RLock()
	defer l.contentMu.RUnlock()
	return l.thumbnail(ctx, id)
}
func (l *Library) thumbnail(ctx context.Context, id string) (string, error) {
	i, e := l.Get(id)
	if e != nil {
		return "", e
	}
	select {
	case thumbnailSlots <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-thumbnailSlots }()
	mu := &thumbLocks[int(id[0])%len(thumbLocks)]
	mu.Lock()
	defer mu.Unlock()
	dst := filepath.Join("thumbs", id+".jpg")
	if s, e := l.Root.Stat(dst); e == nil && s.Size() > 0 {
		return dst, nil
	}
	f, e := l.Root.Open(i.Path)
	if e != nil {
		return "", e
	}
	var img image.Image
	if i.Kind == "photo" {
		cfg, _, de := image.DecodeConfig(f)
		if de == nil && int64(cfg.Width)*int64(cfg.Height) <= 40_000_000 {
			_, _ = f.Seek(0, 0)
			img, e = imaging.Decode(f, imaging.AutoOrientation(true))
		} else {
			e = errors.New("image needs optional ffmpeg preview or exceeds 40 megapixels")
		}
	} else {
		e = errors.New("video needs optional ffmpeg thumbnail")
	}
	f.Close()
	if e == nil && img != nil {
		out, e := l.Root.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return "", e
		}
		e = jpeg.Encode(out, imaging.Fit(img, 640, 480, imaging.Lanczos), &jpeg.Options{Quality: 82})
		ce := out.Close()
		if e != nil || ce != nil {
			_ = l.Root.Remove(dst)
			return "", errors.Join(e, ce)
		}
		return dst, nil
	}
	ff := helper("ffmpeg")
	if ff == "" {
		return "", e
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	temp := filepath.Join("staging", id+".jpg")
	args := []string{"-v", "error", "-nostdin", "-y", "-threads", "1", "-protocol_whitelist", "file,pipe", "-format_whitelist", allowedFormats}
	if i.Kind == "video" {
		args = append(args, "-ss", "0")
	}
	args = append(args, "-i", filepath.Join(l.Dir, i.Path), "-frames:v", "1", "-vf", "scale=640:480:force_original_aspect_ratio=decrease", "-threads", "1", filepath.Join(l.Dir, temp))
	if e = exec.CommandContext(ctx, ff, args...).Run(); e != nil {
		_ = l.Root.Remove(temp)
		return "", fmt.Errorf("preview unavailable: %w", e)
	}
	if e = l.Root.Rename(temp, dst); e != nil {
		return "", e
	}
	return dst, nil
}
func (l *Library) Media(w http.ResponseWriter, r *http.Request, id, variant string) {
	l.contentMu.RLock()
	locked := true
	defer func() {
		if locked {
			l.contentMu.RUnlock()
		}
	}()
	i, e := l.Get(id)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	p := i.Path
	switch variant {
	case "thumb":
		p, e = l.thumbnail(r.Context(), id)
	case "preview":
		p = filepath.Join("previews", id+".mp4")
		if _, e = l.Root.Stat(p); e != nil {
			http.Error(w, "Create a compatible preview first", http.StatusNotFound)
			return
		}
	case "original":
	default:
		http.NotFound(w, r)
		return
	}
	if e != nil {
		http.Error(w, "Preview unavailable; open the item for format information", http.StatusUnsupportedMediaType)
		return
	}
	f, e := l.Root.Open(p)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	l.contentMu.RUnlock()
	locked = false
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasSuffix(p, ".jpg") {
		w.Header().Set("Content-Type", "image/jpeg")
	}
	http.ServeContent(w, r, filepath.Base(p), s.ModTime(), f)
}
func (l *Library) MakePreview(ctx context.Context, id string) error {
	l.contentMu.RLock()
	defer l.contentMu.RUnlock()
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	i, e := l.Get(id)
	if e != nil {
		return e
	}
	if i.Kind != "video" {
		return errors.New("select a video")
	}
	input, e := l.Root.Open(i.Path)
	if e != nil {
		return e
	}
	info, e := input.Stat()
	input.Close()
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return errors.New("video is not a regular managed file")
	}

	ff := helper("ffmpeg")
	if ff == "" {
		return errors.New("install ffmpeg to create compatible video previews")
	}
	dst := filepath.Join("previews", id+".mp4")
	if _, e = l.Root.Stat(dst); e == nil {
		return nil
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	mu := &thumbLocks[int(id[0])%len(thumbLocks)]
	mu.Lock()
	defer mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	tmp := filepath.Join("staging", id+".mp4")
	cmd := exec.CommandContext(ctx, ff, "-v", "error", "-nostdin", "-y", "-threads", "2", "-protocol_whitelist", "file,pipe", "-format_whitelist", allowedFormats, "-i", filepath.Join(l.Dir, i.Path), "-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=1920:1080:force_original_aspect_ratio=decrease:force_divisible_by=2", "-c:v", "libx264", "-preset", "fast", "-crf", "23", "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", filepath.Join(l.Dir, tmp))
	if e = cmd.Run(); e != nil {
		_ = l.Root.Remove(tmp)
		return fmt.Errorf("preview conversion failed: %w", e)
	}
	return l.Root.Rename(tmp, dst)
}
