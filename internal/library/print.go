package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/disintegration/imaging"
	"github.com/go-pdf/fpdf"
	"github.com/rwcarlsen/goexif/exif"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

const MaxPrintPhotos = 120

var printSlots = make(chan struct{}, 1)

type PrintOptions struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Title       string         `json:"title"`
	Paper       string         `json:"paper"`
	Orientation string         `json:"orientation"`
	Margin      float64        `json:"margin"` // millimetres
	Layout      int            `json:"layout"` // book photos per page
	Fit         string         `json:"fit"`
	Placement   string         `json:"placement"`
	WeekStart   int            `json:"weekStart"` // 0 Sunday, 1 Monday
	StartMonth  string         `json:"startMonth"`
	EndMonth    string         `json:"endMonth"`
	Cover       bool           `json:"cover"`
	PageNumbers bool           `json:"pageNumbers"`
	Entries     []GalleryEntry `json:"entries"`
}
type PrintCollection struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Photos int    `json:"photos"`
}
type PrintImage struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Fit    string  `json:"fit"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
}
type PrintText struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Size float64 `json:"size"`
	Bold bool    `json:"bold"`
	Text string  `json:"text"`
}
type PrintLine struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	X2 float64 `json:"x2"`
	Y2 float64 `json:"y2"`
}
type PrintPage struct {
	Label    string       `json:"label"`
	Images   []PrintImage `json:"images"`
	Texts    []PrintText  `json:"texts"`
	Lines    []PrintLine  `json:"lines"`
	Warnings []string     `json:"warnings"`
}
type PrintPlan struct {
	Width  float64     `json:"width"`
	Height float64     `json:"height"`
	Pages  []PrintPage `json:"pages"`
}

func PrintFont(bold bool) []byte {
	if bold {
		return gobold.TTF
	}
	return goregular.TTF
}
func printDocument() *fpdf.Fpdf {
	p := fpdf.New("P", "pt", "A4", "")
	p.SetAutoPageBreak(false, 0)
	p.SetMargins(0, 0, 0)
	p.SetCellMargin(0)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	p.SetFont("Go", "", 12)
	return p
}
func validatePrintText(s string, limit int) error {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return fmt.Errorf("print text must be valid UTF-8 and at most %d characters", limit)
	}
	font, e := sfnt.Parse(goregular.TTF)
	if e != nil {
		return e
	}
	var buf sfnt.Buffer
	for _, r := range s {
		if r == '\n' {
			continue
		}
		if unicode.IsControl(r) {
			return errors.New("print text contains unsupported control characters")
		}
		g, e := font.GlyphIndex(&buf, r)
		if e != nil || g == 0 {
			return fmt.Errorf("the bundled print font cannot display %q; change this character before previewing", r)
		}
	}
	return nil
}
func ValidatePrint(o PrintOptions) error {
	if o.Kind != "calendar" && o.Kind != "book" {
		return errors.New("choose a calendar or photo book")
	}
	if strings.TrimSpace(o.Title) == "" {
		return errors.New("give the collection a title")
	}
	if e := validatePrintText(o.Title, 160); e != nil {
		return e
	}
	if o.Paper != "A4" && o.Paper != "Letter" && o.Paper != "Square" {
		return errors.New("choose A4, Letter or Square paper")
	}
	if o.Orientation != "portrait" && o.Orientation != "landscape" {
		return errors.New("choose portrait or landscape")
	}
	if math.IsNaN(o.Margin) || math.IsInf(o.Margin, 0) || o.Margin < 5 || o.Margin > 30 {
		return errors.New("margins must be 5 to 30 mm")
	}
	if o.Layout != 1 && o.Layout != 2 && o.Layout != 4 {
		return errors.New("choose 1, 2 or 4 photos per book page")
	}
	if o.Fit != "fit" && o.Fit != "fill" {
		return errors.New("choose fit whole photo or fill and crop")
	}
	if o.Placement != "top" && o.Placement != "left" {
		return errors.New("choose photo above or beside the calendar")
	}
	if o.WeekStart != 0 && o.WeekStart != 1 {
		return errors.New("choose Sunday or Monday week start")
	}
	if o.Kind == "calendar" {
		a, e := time.Parse("2006-01", o.StartMonth)
		b, f := time.Parse("2006-01", o.EndMonth)
		if e != nil || f != nil || a.Year() < 1850 || b.Year() > 2200 || a.After(b) {
			return errors.New("choose a valid calendar month range from 1850 through 2200")
		}
		months := (b.Year()-a.Year())*12 + int(b.Month()-a.Month()) + 1
		if months > 36 {
			return errors.New("print at most 36 calendar months at a time")
		}
	}
	if len(o.Entries) < 1 || len(o.Entries) > MaxPrintPhotos {
		return fmt.Errorf("select 1 to %d photos", MaxPrintPhotos)
	}
	seen := map[string]bool{}
	for _, v := range o.Entries {
		if len(v.ID) != 64 || strings.Trim(v.ID, "0123456789abcdef") != "" || seen[v.ID] {
			return errors.New("select distinct valid photos")
		}
		seen[v.ID] = true
		for _, t := range []struct {
			s string
			n int
		}{{v.Title, 160}, {v.Caption, 600}} {
			if e := validatePrintText(t.s, t.n); e != nil {
				return e
			}
		}
	}
	if o.ID != "" && (len(o.ID) != 32 || strings.Trim(o.ID, "0123456789abcdef") != "") {
		return errors.New("invalid saved collection")
	}
	return nil
}
func (l *Library) PrintCollections() ([]PrintCollection, error) {
	out := []PrintCollection{}
	rows, e := l.DB.Query("SELECT id,options FROM print_collections ORDER BY lower(json_extract(options,'$.title')),id LIMIT 100")
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var id, s string
		if e = rows.Scan(&id, &s); e != nil {
			return out, e
		}
		var o PrintOptions
		if e = json.Unmarshal([]byte(s), &o); e != nil {
			return out, e
		}
		out = append(out, PrintCollection{id, o.Title, o.Kind, len(o.Entries)})
	}
	return out, rows.Err()
}
func (l *Library) PrintCollection(id string) (PrintOptions, error) {
	var s string
	var o PrintOptions
	e := l.DB.QueryRow("SELECT options FROM print_collections WHERE id=?", id).Scan(&s)
	if e == nil {
		e = json.Unmarshal([]byte(s), &o)
	}
	return o, e
}
func (l *Library) SavePrintCollection(ctx context.Context, o PrintOptions) (PrintOptions, error) {
	if e := ValidatePrint(o); e != nil {
		return o, e
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return o, e
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return o, e
	}
	for n, v := range o.Entries {
		i, e := l.Get(v.ID)
		if e != nil || i.Kind != "photo" {
			return o, fmt.Errorf("photo %d is missing or is a video; remove it from this collection", n+1)
		}
	}
	if o.ID == "" {
		var count int
		if e := l.DB.QueryRow("SELECT count(*) FROM print_collections").Scan(&count); e != nil {
			return o, e
		}
		if count >= 100 {
			return o, errors.New("remove a saved collection before creating more (limit 100)")
		}
		b := make([]byte, 16)
		if _, e := rand.Read(b); e != nil {
			return o, e
		}
		o.ID = hex.EncodeToString(b)
	}
	b, e := json.Marshal(o)
	if e != nil {
		return o, e
	}
	_, e = l.DB.ExecContext(ctx, "INSERT INTO print_collections(id,options) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET options=excluded.options", o.ID, string(b))
	return o, e
}
func (l *Library) DeletePrintCollection(ctx context.Context, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return e
	}
	defer unlockWriter(l.writer)
	_, e := l.DB.ExecContext(ctx, "DELETE FROM print_collections WHERE id=?", id)
	return e
}
func printSize(o PrintOptions) (float64, float64) {
	w, h := 595.28, 841.89
	if o.Paper == "Letter" {
		w, h = 612, 792
	}
	if o.Paper == "Square" {
		w, h = 612, 612
	}
	if o.Orientation == "landscape" {
		w, h = h, w
	}
	return w, h
}
func (p *PrintPage) text(font *fpdf.Fpdf, s string, x, y, w, size float64, bold bool, maxLines int) {
	style := ""
	if bold {
		style = "B"
	}
	font.SetFont("Go", style, size)
	// SplitText uses actual embedded-font metrics. Preserve explicit line breaks.
	lines := font.SplitText(s, w)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		last := []rune(lines[len(lines)-1])
		for len(last) > 0 && font.GetStringWidth(string(last)+"...") > w {
			last = last[:len(last)-1]
		}
		lines[len(lines)-1] = string(last) + "..."
		p.Warnings = append(p.Warnings, "Some text is shortened to fit. Edit the title or caption to show it in full.")
	}
	for n, line := range lines {
		p.Texts = append(p.Texts, PrintText{x, y + float64(n)*size*1.3, size, bold, line})
	}
}
func (l *Library) printDimensions(id string) (int, int, error) {
	i, e := l.Get(id)
	if e != nil {
		return 0, 0, errors.New("photo no longer exists; remove it from the collection")
	}
	if i.Kind != "photo" {
		return 0, 0, errors.New("print collections support photos only")
	}
	if e = l.checkDeletionPath(i.Path); e != nil {
		return 0, 0, e
	}
	f, e := l.Root.Open(i.Path)
	if e != nil {
		return 0, 0, e
	}
	defer f.Close()
	c, _, e := image.DecodeConfig(io.LimitReader(f, 256<<20))
	if e != nil {
		return 0, 0, errors.New("convert this photo to PNG or JPEG before printing")
	}
	if c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 40_000_000 {
		return 0, 0, errors.New("print sources must be at most 40 megapixels")
	}
	if _, e = f.Seek(0, 0); e != nil {
		return 0, 0, e
	}
	if x, e := exif.Decode(io.LimitReader(f, 32<<20)); e == nil {
		if tag, e := x.Get(exif.Orientation); e == nil {
			if n, e := tag.Int(0); e == nil && n >= 5 && n <= 8 {
				c.Width, c.Height = c.Height, c.Width
			}
		}
	}
	scale := math.Min(1, 4000/math.Max(float64(c.Width), float64(c.Height)))
	return int(float64(c.Width) * scale), int(float64(c.Height) * scale), nil
}
func (p *PrintPage) photo(entry GalleryEntry, wpx, hpx int, x, y, w, h float64, fit string) {
	p.Images = append(p.Images, PrintImage{entry.ID, x, y, w, h, fit, wpx, hpx})
	scale := math.Min(w/float64(wpx), h/float64(hpx))
	if fit == "fill" {
		scale = math.Max(w/float64(wpx), h/float64(hpx))
		if (float64(wpx)*scale-w) > 1 || (float64(hpx)*scale-h) > 1 {
			p.Warnings = append(p.Warnings, "A photo is cropped to fill its frame. Choose Fit whole photo to preserve its edges.")
		}
	}
	if 72/scale < 150 {
		p.Warnings = append(p.Warnings, "A photo is below 150 DPI at this print size and may look soft.")
	}
}
func (l *Library) buildPrintPlan(ctx context.Context, o PrintOptions) (PrintPlan, error) {
	w, h := printSize(o)
	plan := PrintPlan{Width: w, Height: h, Pages: []PrintPage{}}
	font := printDocument()
	if e := font.Error(); e != nil {
		return plan, e
	}
	m := o.Margin * 72 / 25.4
	cw, ch := w-2*m, h-2*m
	dims := map[string][2]int{}
	for n, v := range o.Entries {
		if e := ctx.Err(); e != nil {
			return plan, e
		}
		a, b, e := l.printDimensions(v.ID)
		if e != nil {
			return plan, fmt.Errorf("photo %d: %w", n+1, e)
		}
		dims[v.ID] = [2]int{a, b}
	}
	addPhoto := func(p *PrintPage, v GalleryEntry, x, y, w, h float64) {
		d := dims[v.ID]
		p.photo(v, d[0], d[1], x, y, w, h, o.Fit)
	}
	finish := func(p PrintPage) {
		if o.PageNumbers {
			p.text(font, strconv.Itoa(len(plan.Pages)+1), w-m-24, h-m+1, 24, 9, false, 1)
		}
		plan.Pages = append(plan.Pages, p)
	}
	if o.Kind == "calendar" {
		start, _ := time.Parse("2006-01", o.StartMonth)
		end, _ := time.Parse("2006-01", o.EndMonth)
		for month, n := start, 0; !month.After(end); month, n = month.AddDate(0, 1, 0), n+1 {
			p := PrintPage{Label: month.Format("January 2006")}
			p.text(font, o.Title, m, m+18, cw, 17, true, 2)
			p.text(font, p.Label, m, m+64, cw, 22, true, 1)
			x, y, gw, gh := m, m+88, cw, ch-110
			px, py, pw, ph := m, y, cw, gh*.50
			if o.Placement == "left" {
				pw = (cw - 16) * .48
				ph = gh
				x = m + pw + 16
				gw = cw - pw - 16
			} else {
				y += ph + 30
				gh = ch - 110 - ph - 30
			}
			entry := o.Entries[n%len(o.Entries)]
			addPhoto(&p, entry, px, py, pw, ph-30)
			p.text(font, strings.TrimSpace(entry.Title+"\n"+entry.Caption), px, py+ph-15, pw, 9, false, 2)
			// Every month gets six rows, making Sunday/Monday and leap-year behavior stable.
			cellW, cellH := gw/7, (gh-20)/6
			week := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
			for col := 0; col < 7; col++ {
				p.text(font, week[(col+o.WeekStart)%7], x+float64(col)*cellW+4, y+12, cellW-8, 9, true, 1)
			}
			for row := 0; row <= 6; row++ {
				yy := y + 20 + float64(row)*cellH
				p.Lines = append(p.Lines, PrintLine{x, yy, x + gw, yy})
			}
			for col := 0; col <= 7; col++ {
				xx := x + float64(col)*cellW
				p.Lines = append(p.Lines, PrintLine{xx, y + 20, xx, y + 20 + 6*cellH})
			}
			first := (int(month.Weekday()) - o.WeekStart + 7) % 7
			days := month.AddDate(0, 1, -1).Day()
			for day := 1; day <= days; day++ {
				slot := first + day - 1
				p.text(font, strconv.Itoa(day), x+float64(slot%7)*cellW+5, y+20+float64(slot/7)*cellH+14, cellW-10, 10, false, 1)
			}
			finish(p)
		}
	} else {
		if o.Cover {
			p := PrintPage{Label: "Cover"}
			p.text(font, o.Title, m, m+26, cw, 26, true, 3)
			addPhoto(&p, o.Entries[0], m, m+120, cw, ch-160)
			p.text(font, o.Entries[0].Caption, m, h-m-20, cw, 10, false, 2)
			finish(p)
		}
		cols, rows := 1, 1
		if o.Layout == 2 {
			if w > h {
				cols = 2
			} else {
				rows = 2
			}
		}
		if o.Layout == 4 {
			cols, rows = 2, 2
		}
		per := cols * rows
		for start := 0; start < len(o.Entries); start += per {
			p := PrintPage{Label: fmt.Sprintf("Photos %d-%d", start+1, min(start+per, len(o.Entries)))}
			p.text(font, o.Title, m, m+18, cw, 16, true, 2)
			gap := 16.0
			bw := (cw - gap*float64(cols-1)) / float64(cols)
			bh := (ch - 65 - gap*float64(rows-1)) / float64(rows)
			for k := 0; k < per && start+k < len(o.Entries); k++ {
				entry := o.Entries[start+k]
				x := m + float64(k%cols)*(bw+gap)
				y := m + 52 + float64(k/cols)*(bh+gap)
				captionH := 0.0
				if entry.Title != "" || entry.Caption != "" {
					captionH = 60
				}
				addPhoto(&p, entry, x, y, bw, bh-captionH)
				if captionH > 0 {
					p.text(font, entry.Title, x, y+bh-captionH+15, bw, 10, true, 1)
					p.text(font, entry.Caption, x, y+bh-captionH+30, bw, 9, false, 3)
				}
			}
			finish(p)
		}
	}
	return plan, font.Error()
}
func (l *Library) PreviewPrint(ctx context.Context, o PrintOptions) (PrintPlan, error) {
	if e := ValidatePrint(o); e != nil {
		return PrintPlan{}, e
	}
	select {
	case printSlots <- struct{}{}:
		defer func() { <-printSlots }()
	case <-ctx.Done():
		return PrintPlan{}, ctx.Err()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return PrintPlan{}, e
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return PrintPlan{}, e
	}
	return l.buildPrintPlan(ctx, o)
}

// ExportPrint uses the very same geometry/text as PreviewPrint. Output names
// come only from the native picker. Originals, catalog paths, EXIF and people
// labels are never embedded. The destination must not already exist.
func (l *Library) ExportPrint(ctx context.Context, o PrintOptions, destination string) error {
	if e := ValidatePrint(o); e != nil {
		return e
	}
	select {
	case printSlots <- struct{}{}:
		defer func() { <-printSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return e
	}
	defer unlockWriter(l.writer)
	if e := l.checkPendingDeletions(); e != nil {
		return e
	}
	l.contentMu.RLock()
	defer l.contentMu.RUnlock()
	plan, e := l.buildPrintPlan(ctx, o)
	if e != nil {
		return e
	}
	p := printDocument()
	p.SetTitle(o.Title, true)
	p.SetCreator("GallerySplat", true)
	// FPDF always writes dates. Suppress only those two entries after generation,
	// preserving byte offsets; no maintenance timestamp enters exported metadata.
	p.SetCreationDate(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC))
	p.SetModificationDate(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC))
	images := map[string]string{}
	totalBytes := 0
	for _, page := range plan.Pages {
		for _, im := range page.Images {
			if images[im.ID] != "" {
				continue
			}
			if e = ctx.Err(); e != nil {
				return e
			}
			done, e := photoSlot(ctx)
			if e != nil {
				return e
			}
			img, _, e := l.photoForEditing(ctx, im.ID)
			if e != nil {
				done()
				return e
			}
			background := imaging.New(img.Bounds().Dx(), img.Bounds().Dy(), imageWhite)
			flat := imaging.Overlay(background, img, imageOrigin, 1)
			var b bytes.Buffer
			e = jpeg.Encode(&b, flat, &jpeg.Options{Quality: 94})
			done()
			if e != nil {
				return e
			}
			totalBytes += b.Len()
			if totalBytes > 96<<20 {
				return errors.New("this PDF would exceed 96 MB of photo data; split it into smaller collections")
			}
			name := fmt.Sprintf("photo%d", len(images)+1)
			p.RegisterImageOptionsReader(name, fpdf.ImageOptions{ImageType: "JPG"}, &b)
			images[im.ID] = name
		}
	}
	for _, page := range plan.Pages {
		if e = ctx.Err(); e != nil {
			return e
		}
		p.AddPageFormat("P", fpdf.SizeType{Wd: plan.Width, Ht: plan.Height})
		for _, im := range page.Images {
			scale := math.Min(im.W/float64(im.Width), im.H/float64(im.Height))
			if im.Fit == "fill" {
				scale = math.Max(im.W/float64(im.Width), im.H/float64(im.Height))
			}
			w, h := float64(im.Width)*scale, float64(im.Height)*scale
			p.ClipRect(im.X, im.Y, im.W, im.H, false)
			p.ImageOptions(images[im.ID], im.X+(im.W-w)/2, im.Y+(im.H-h)/2, w, h, false, fpdf.ImageOptions{ImageType: "JPG"}, 0, "")
			p.ClipEnd()
		}
		p.SetDrawColor(190, 197, 207)
		p.SetLineWidth(.5)
		for _, line := range page.Lines {
			p.Line(line.X, line.Y, line.X2, line.Y2)
		}
		p.SetTextColor(15, 23, 42)
		for _, t := range page.Texts {
			style := ""
			if t.Bold {
				style = "B"
			}
			p.SetFont("Go", style, t.Size)
			p.Text(t.X, t.Y, t.Text)
		}
	}
	var data bytes.Buffer
	if e = p.Output(&data); e != nil {
		return e
	}
	b := data.Bytes()
	// The info dictionary is written after image/content streams by pinned FPDF.
	// Mask only its final occurrences, leaving JPEG bytes and xref offsets intact.
	for _, key := range []string{"CreationDate", "ModDate"} {
		marker := []byte("/" + key + " (D:20000101000000)")
		at := bytes.LastIndex(b, marker)
		if at < 0 {
			return errors.New("PDF metadata could not be sanitized")
		}
		for n := at; n < at+len(marker); n++ {
			b[n] = ' '
		}
	}

	if e = ctx.Err(); e != nil {
		return e
	}
	out, e := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("choose a new PDF filename: %w", e)
	}
	complete := false
	defer func() {
		out.Close()
		if !complete {
			os.Remove(destination)
		}
	}()
	if _, e = io.Copy(out, &contextReader{ctx: ctx, r: bytes.NewReader(b)}); e != nil {
		return e
	}
	if e = out.Sync(); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	complete = true
	return nil
}

func (l *Library) PrintPreviewPhoto(ctx context.Context, id string, out io.Writer) error {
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
	img = imaging.Fit(img, 1200, 1200, imaging.Lanczos)
	background := imaging.New(img.Bounds().Dx(), img.Bounds().Dy(), imageWhite)
	return jpeg.Encode(out, imaging.Overlay(background, img, imageOrigin, 1), &jpeg.Options{Quality: 85})
}
