package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/disintegration/imaging"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const editPixels = 16_000_000
const editUpload = 64 << 20

var photoEditSlots = make(chan struct{}, 1)

func photoSlot(ctx context.Context) (func(), error) {
	select {
	case photoEditSlots <- struct{}{}:
		return func() { <-photoEditSlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *Library) photoForEditing(ctx context.Context, id string) (image.Image, Item, error) {
	i, e := l.Get(id)
	if e != nil {
		return nil, i, e
	}
	if i.Kind != "photo" || !strings.HasPrefix(i.Path, "media/") {
		return nil, i, errors.New("select a managed photo")
	}
	if e = l.checkDeletionPath(i.Path); e != nil {
		return nil, i, e
	}
	f, e := l.Root.Open(i.Path)
	if e != nil {
		return nil, i, e
	}
	defer f.Close()
	config, _, e := image.DecodeConfig(io.LimitReader(f, 256<<20))
	if e != nil {
		return nil, i, errors.New("this format cannot be edited here; convert a copy to PNG or JPEG first")
	}
	if config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 40_000_000 {
		return nil, i, errors.New("editing supports source images up to 40 megapixels")
	}
	if e = ctx.Err(); e != nil {
		return nil, i, e
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil, i, e
	}
	img, e := imaging.Decode(io.LimitReader(f, 256<<20), imaging.AutoOrientation(true))
	if e != nil {
		return nil, i, e
	}
	if img.Bounds().Dx() > 4000 || img.Bounds().Dy() > 4000 {
		img = imaging.Fit(img, 4000, 4000, imaging.Lanczos)
	}
	return img, i, ctx.Err()
}

// PhotoForEditing normalizes orientation and strips metadata. Large sources are
// fitted to a 4000-pixel working copy; originals always remain unchanged.
func (l *Library) PhotoForEditing(ctx context.Context, id string, out io.Writer) error {
	done, e := photoSlot(ctx)
	if e != nil {
		return e
	}
	defer done()
	l.contentMu.RLock()
	defer l.contentMu.RUnlock()
	img, _, e := l.photoForEditing(ctx, id)
	if e != nil {
		return e
	}
	return png.Encode(out, img)
}

func editTemporaryName(ext string) string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return "staging/edit-" + hex.EncodeToString(b[:]) + ext
}

type editedOutput struct{ path, name, kind string }

func (l *Library) SavePhotoEdit(ctx context.Context, id, name string, input io.Reader) (Item, error) {
	done, e := photoSlot(ctx)
	if e != nil {
		return Item{}, e
	}
	defer done()
	b, e := io.ReadAll(io.LimitReader(input, editUpload+1))
	if e != nil {
		return Item{}, e
	}
	if len(b) > editUpload {
		return Item{}, errors.New("edited PNG must be smaller than 64 MB")
	}
	c, format, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || format != "png" || c.Width < 1 || c.Height < 1 || c.Width > 8192 || c.Height > 8192 || int64(c.Width)*int64(c.Height) > editPixels {
		return Item{}, errors.New("save a PNG of up to 16 megapixels and 8192 pixels per edge")
	}
	img, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		return Item{}, e
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e = lockWriter(l.writer); e != nil {
		return Item{}, errors.New("another library operation is writing; try again after it finishes")
	}
	defer unlockWriter(l.writer)
	if e = l.checkPendingDeletions(); e != nil {
		return Item{}, e
	}
	original, e := l.Get(id)
	if e != nil {
		return Item{}, errors.New("the original is no longer in this library; reopen a photo to edit")
	}
	if original.Kind != "photo" {
		return Item{}, errors.New("select a photo")
	}
	if strings.TrimSpace(name) == "" {
		name = strings.TrimSuffix(original.Name, filepath.Ext(original.Name)) + "-edited.png"
	}
	if len(name) > 160 {
		return Item{}, errors.New("use an image name shorter than 160 characters")
	}
	name = safeName(strings.TrimSuffix(name, filepath.Ext(name))) + ".png"
	temp := editTemporaryName(".png")
	defer l.Root.Remove(temp)
	f, e := l.Root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return Item{}, e
	}
	e = png.Encode(f, img)
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return Item{}, e
	}
	items, e := l.registerEdits(ctx, original, []editedOutput{{temp, name, "photo"}})
	if e != nil {
		return Item{}, e
	}
	return items[0], nil
}

// registerEdits is called with the catalog writer lock. All outputs are staged
// before catalog changes. Existing content is reused; source records are untouched.
func (l *Library) registerEdits(ctx context.Context, original Item, outputs []editedOutput) (items []Item, err error) {
	created := []string{}
	committed := false
	defer func() {
		if !committed {
			for _, p := range created {
				_ = l.Root.Remove(p)
			}
		}
	}()
	items = make([]Item, 0, len(outputs))
	newItems := []Item{}
	reserved := map[string]Item{}
	for _, o := range outputs {
		f, e := l.Root.Open(o.path)
		if e != nil {
			return nil, e
		}
		id, size, e := hashReader(&contextReader{ctx: ctx, r: f})
		if e != nil {
			f.Close()
			return nil, e
		}
		if existing, ok := reserved[id]; ok {
			f.Close()
			items = append(items, existing)
			continue
		}
		if existing, e := l.Get(id); e == nil {
			f.Close()
			items = append(items, existing)
			continue
		}
		if size > 8<<30 {
			f.Close()
			return nil, errors.New("an edited video must be smaller than 8 GB")
		}
		path := filepath.ToSlash(filepath.Join("media", "Edits", strconv.Itoa(original.Year), id[:16]+"_"+safeName(o.name)))
		if e = l.Root.MkdirAll(filepath.Dir(path), 0700); e != nil {
			f.Close()
			return nil, e
		}
		if _, e = f.Seek(0, 0); e == nil {
			e = l.copyExclusive(ctx, f, path, id, size, true)
		}
		f.Close()
		if e != nil {
			return nil, e
		}
		created = append(created, path)
		i := Item{CaptureInfo: original.CaptureInfo, ID: id, Name: safeName(o.name), Path: path, Kind: o.kind, Year: original.Year, DateSource: "edited copy", Size: size, People: original.People, Labels: original.Labels, Suggested: []string{}}
		items = append(items, i)
		newItems = append(newItems, i)
		reserved[id] = i
	}
	tx, e := beginWrite(ctx, l.DB)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	for _, i := range newItems {
		if _, e = tx.Exec("INSERT INTO media(id,name,path,kind,year,date_source,size,people,suggested,labels,capture_date,date_precision,date_estimated) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", i.ID, i.Name, i.Path, i.Kind, i.Year, i.DateSource, i.Size, encoded(i.People), encoded(i.Suggested), encoded(i.Labels), i.CaptureDate, i.DatePrecision, i.DateEstimated); e != nil {
			return nil, e
		}
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	committed = true
	return items, nil
}

type VideoDetails struct {
	Duration float64 `json:"duration"`
	Audio    bool    `json:"audio"`
}
type TimeRange struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}
type VideoEdit struct {
	ID    string  `json:"id"`
	Mode  string  `json:"mode"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

func (l *Library) videoDetails(ctx context.Context, id string) (VideoDetails, Item, error) {
	var details VideoDetails
	i, e := l.Get(id)
	if e != nil {
		return details, i, e
	}
	if i.Kind != "video" || !strings.HasPrefix(i.Path, "media/") {
		return details, i, errors.New("select a managed video")
	}
	if e = l.checkDeletionPath(i.Path); e != nil {
		return details, i, e
	}
	probe := helper("ffprobe")
	if probe == "" {
		return details, i, errors.New("install FFmpeg and ffprobe locally to edit videos")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, probe, "-v", "error", "-protocol_whitelist", "file,pipe", "-format_whitelist", allowedFormats, "-show_entries", "format=duration:stream=codec_type,duration", "-of", "json", filepath.Join(l.Dir, i.Path))
	configureFaceCommand(cmd)
	cmd.WaitDelay = 2 * time.Second
	var output cappedOutput
	output.limit = 65536
	cmd.Stdout = &output
	cmd.Stderr = io.Discard
	if e = cmd.Run(); e != nil {
		return details, i, errors.New("could not read video duration with ffprobe")
	}
	var d struct {
		Format  struct{ Duration string }
		Streams []struct {
			Codec_type string
			Duration   string
		}
	}
	if e = json.Unmarshal(output.Bytes(), &d); e != nil {
		return details, i, e
	}
	details.Duration, _ = strconv.ParseFloat(d.Format.Duration, 64)
	for _, s := range d.Streams {
		if s.Codec_type == "audio" {
			details.Audio = true
		}
		if details.Duration == 0 && s.Codec_type == "video" {
			details.Duration, _ = strconv.ParseFloat(s.Duration, 64)
		}
	}
	if !finite(details.Duration) || details.Duration <= 0 || details.Duration > 86400 {
		return details, i, errors.New("video editing supports finite videos up to 24 hours")
	}
	return details, i, nil
}
func (l *Library) VideoInfo(ctx context.Context, id string) (VideoDetails, error) {
	l.contentMu.RLock()
	defer l.contentMu.RUnlock()
	d, _, e := l.videoDetails(ctx, id)
	return d, e
}

type cappedOutput struct {
	bytes.Buffer
	limit int
}

func (b *cappedOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("helper output exceeded its limit")
	}
	return b.Buffer.Write(p)
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func videoRanges(v VideoEdit, duration float64) ([]TimeRange, error) {
	if !finite(v.Start) || !finite(v.End) || v.Start < 0 || v.End < 0 || v.Start >= duration {
		return nil, errors.New("use times within the video")
	}
	if v.Mode == "split" {
		if v.Start < .05 || duration-v.Start < .05 {
			return nil, errors.New("split away from the start and end")
		}
		return []TimeRange{{0, v.Start}, {v.Start, duration}}, nil
	}
	if v.End > duration+.001 || v.End-v.Start < .05 {
		return nil, errors.New("end must follow start by at least 0.05 seconds")
	}
	if v.Mode == "trim" {
		return []TimeRange{{v.Start, v.End}}, nil
	}
	if v.Mode != "cut" {
		return nil, errors.New("choose trim, cut, or split")
	}
	ranges := []TimeRange{}
	if v.Start >= .05 {
		ranges = append(ranges, TimeRange{0, v.Start})
	}
	if duration-v.End >= .05 {
		ranges = append(ranges, TimeRange{v.End, duration})
	}
	if len(ranges) == 0 {
		return nil, errors.New("the cut would remove the entire video")
	}
	return ranges, nil
}

func (l *Library) EditVideo(ctx context.Context, v VideoEdit) ([]Item, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return nil, errors.New("another library operation is writing")
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return nil, e
	}
	d, original, e := l.videoDetails(ctx, v.ID)
	if e != nil {
		return nil, e
	}
	ranges, e := videoRanges(v, d.Duration)
	if e != nil {
		return nil, e
	}
	ff := helper("ffmpeg")
	if ff == "" {
		return nil, errors.New("install FFmpeg to edit videos")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	outputs := []editedOutput{}
	defer func() {
		for _, o := range outputs {
			_ = l.Root.Remove(o.path)
		}
	}()
	groups := [][]TimeRange{ranges}
	if v.Mode == "split" {
		groups = [][]TimeRange{{ranges[0]}, {ranges[1]}}
	}
	for n, group := range groups {
		temp := editTemporaryName(".mp4")
		outputs = append(outputs, editedOutput{temp, strings.TrimSuffix(original.Name, filepath.Ext(original.Name)) + fmt.Sprintf("-%s-%d.mp4", v.Mode, n+1), "video"})
		chains := []string{}
		concat := ""
		for j, r := range group {
			chains = append(chains, fmt.Sprintf("[0:v:0]trim=start=%.6f:end=%.6f,setpts=PTS-STARTPTS[v%d]", r.Start, r.End, j))
			concat += fmt.Sprintf("[v%d]", j)
			if d.Audio {
				chains = append(chains, fmt.Sprintf("[0:a:0]atrim=start=%.6f:end=%.6f,asetpts=PTS-STARTPTS[a%d]", r.Start, r.End, j))
				concat += fmt.Sprintf("[a%d]", j)
			}
		}
		audio := 0
		if d.Audio {
			audio = 1
		}
		chains = append(chains, fmt.Sprintf("%sconcat=n=%d:v=1:a=%d[vout]%s", concat, len(group), audio, map[bool]string{true: "[aout]", false: ""}[d.Audio]))
		chains = append(chains, "[vout]scale=trunc(iw/2)*2:trunc(ih/2)*2[video]")
		args := []string{"-v", "error", "-nostdin", "-n", "-threads", "2", "-protocol_whitelist", "file,pipe", "-format_whitelist", allowedFormats, "-i", filepath.Join(l.Dir, original.Path), "-filter_complex_threads", "1", "-filter_complex", strings.Join(chains, ";"), "-map", "[video]"}
		if d.Audio {
			args = append(args, "-map", "[aout]", "-c:a", "aac")
		}
		args = append(args, "-map_metadata", "-1", "-c:v", "libx264", "-preset", "fast", "-crf", "23", "-pix_fmt", "yuv420p", "-threads", "2", "-movflags", "+faststart", "-fs", "8589934592", filepath.Join(l.Dir, temp))
		cmd := exec.CommandContext(ctx, ff, args...)
		configureFaceCommand(cmd)
		cmd.WaitDelay = 3 * time.Second
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if e = cmd.Run(); e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("video processing failed; no edited clips were added")
		}
		info, e := l.Root.Stat(temp)
		if e != nil || info.Size() >= 8<<30 {
			return nil, errors.New("video output exceeded the 8 GB limit")
		}
	}
	return l.registerEdits(ctx, original, outputs)
}
