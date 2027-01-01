package desktop

import (
	"archive/zip"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed legal/THIRD-PARTY-NOTICES.txt
var legal embed.FS

// ExportApp only reads the application executable and embedded license notices.
// The caller must obtain destination from the native save dialog, not the renderer.
func ExportApp(executable, destination, goos, arch string) error {
	if goos != "linux" && goos != "windows" && goos != "darwin" {
		return errors.New("unsupported export platform")
	}
	if !strings.HasSuffix(strings.ToLower(destination), ".zip") {
		destination += ".zip"
	}
	input, e := os.Open(executable)
	if e != nil {
		return e
	}
	defer input.Close()
	info, e := input.Stat()
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return errors.New("application executable is unavailable")
	}
	out, e := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("choose a new archive filename: %w", e)
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			_ = os.Remove(destination)
		}
	}()
	z := zip.NewWriter(out)
	defer z.Close()
	prefix := "GallerySplat-" + goos + "-" + arch + "/"
	add := func(name string, mode os.FileMode, data io.Reader) error {
		header := &zip.FileHeader{Name: prefix + name, Method: zip.Deflate}
		header.SetMode(mode)
		if mode.IsDir() {
			header.Method = zip.Store
		}
		w, e := z.CreateHeader(header)
		if e != nil {
			return e
		}
		if data != nil {
			_, e = io.Copy(w, data)
		}
		return e
	}
	if e = add("data/", os.ModeDir|0700, nil); e != nil {
		return e
	}
	executableName := "GallerySplat"
	if goos == "windows" {
		executableName += ".exe"
	}
	if goos == "darwin" {
		executableName = "GallerySplat.app/Contents/MacOS/GallerySplat"
	}
	if e = add(executableName, 0755, input); e != nil {
		return e
	}
	if goos == "darwin" {
		plist := `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict><key>CFBundleName</key><string>GallerySplat</string><key>CFBundleIdentifier</key><string>org.gallerysplat.desktop</string><key>CFBundleExecutable</key><string>GallerySplat</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>0.4.1</string><key>CFBundleVersion</key><string>0.4.1</string><key>LSMinimumSystemVersion</key><string>12.0</string><key>NSHighResolutionCapable</key><true/><key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict></dict></plist>`
		if e = add("GallerySplat.app/Contents/Info.plist", 0644, strings.NewReader(plist)); e != nil {
			return e
		}
	}
	notices, e := legal.ReadFile("legal/THIRD-PARTY-NOTICES.txt")
	if e != nil {
		return e
	}
	if e = add("THIRD-PARTY-NOTICES.txt", 0644, strings.NewReader(string(notices))); e != nil {
		return e
	}
	instructions := `GallerySplat 0.4.1 portable preview

Keep this entire folder in a location your user can write to.
Open GallerySplat, choose a folder and review the library destination before importing.
This export contains no personal media, catalog, labels, source paths or previews.
The adjacent data folder is empty. Back up your whole data folder while the app is closed.

Linux: GTK4 and WebKitGTK 6.0 are required. Windows: WebView2 Runtime is required.
macOS uses system WebKit. No external browser or network connection is required
for ordinary local use once OS runtime prerequisites are installed.
Optional locally installed FFmpeg enables compatible video previews.
People suggestions use names in paths. Optional local face grouping is available
from Face groups; models and private analysis results are excluded from this export.

This preview is unsigned. Follow your operating system's security policies.
Windows and macOS builds need native qualification before broader distribution.
`
	if e = add("START-HERE.txt", 0644, strings.NewReader(instructions)); e != nil {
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
	ok = true
	return nil
}
func ExportName(goos, arch string) string {
	return filepath.Base("GallerySplat-" + goos + "-" + arch + ".zip")
}
