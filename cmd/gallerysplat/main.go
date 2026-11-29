package main

import (
	"flag"
	"fmt"
	"gallerysplat/internal/desktop"
	"gallerysplat/internal/library"
	"github.com/wailsapp/wails/v3/pkg/application"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	exe, e := os.Executable()
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	base := filepath.Dir(exe)
	if runtime.GOOS == "darwin" && strings.HasSuffix(base, filepath.Join("Contents", "MacOS")) {
		base = filepath.Dir(filepath.Dir(filepath.Dir(base)))
	}
	dir := flag.String("data", filepath.Join(base, "data"), "library folder (default: beside application)")
	flag.Parse()
	l, e := library.Open(*dir)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Cannot open GallerySplat library:", e)
		showError(e)
		os.Exit(1)
	}
	defer l.Close()
	stream, e := desktop.StartMedia(l)
	if e != nil {
		showError(e)
		os.Exit(1)
	}
	defer stream.Close()
	server := desktop.New(l)
	server.MediaBase = stream.Base
	server.MediaOrigin = stream.Origin
	defer server.Close()
	app := application.New(application.Options{Name: "GallerySplat", Description: "Your family's photos and films", Assets: application.AssetOptions{Handler: server.Handler()}, Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true}})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "GallerySplat", Width: 1380, Height: 900, MinWidth: 860, MinHeight: 600, URL: "/"})
	server.Pick = func() (string, error) {
		return app.Dialog.OpenFile().SetTitle("Choose photos and videos to copy into GallerySplat").CanChooseDirectories(true).CanChooseFiles(false).AttachToWindow(window).PromptForSingleSelection()
	}

	server.Export = func() (string, error) {
		path, e := app.Dialog.SaveFile().SetMessage("Export GallerySplat without family media").SetFilename(desktop.ExportName(runtime.GOOS, runtime.GOARCH)).AddFilter("ZIP archive", "*.zip").AttachToWindow(window).PromptForSingleSelection()
		if e != nil || path == "" {
			return path, e
		}
		if !strings.HasSuffix(strings.ToLower(path), ".zip") {
			path += ".zip"
		}
		return path, desktop.ExportApp(exe, path, runtime.GOOS, runtime.GOARCH)
	}
	server.OpenLink = app.Browser.OpenURL
	server.SaveGallery = func() (string, error) {
		path, e := app.Dialog.SaveFile().SetMessage("Save standalone photo gallery").SetFilename("photo-gallery.zip").AddFilter("ZIP archive", "*.zip").AttachToWindow(window).PromptForSingleSelection()
		if path != "" && !strings.HasSuffix(strings.ToLower(path), ".zip") {
			path += ".zip"
		}
		return path, e
	}
	server.SavePDF = func() (string, error) {
		path, e := app.Dialog.SaveFile().SetMessage("Save calendar or photo book PDF").SetFilename("photo-collection.pdf").AddFilter("PDF document", "*.pdf").AttachToWindow(window).PromptForSingleSelection()
		if path != "" && !strings.HasSuffix(strings.ToLower(path), ".pdf") {
			path += ".pdf"
		}
		return path, e
	}
	if e = app.Run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

func showError(problem error) {
	app := application.New(application.Options{Name: "GallerySplat", Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true}})
	app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "GallerySplat: library unavailable", Width: 650, Height: 340, HTML: "<html><body style='font:16px system-ui;padding:32px;color:#263746'><h1>Cannot open this library</h1><p>" + html.EscapeString(problem.Error()) + "</p><p>Keep GallerySplat and its data folder in a writable folder. For another library, start GallerySplat with <code>--data /path/to/library</code>.</p></body></html>"})
	_ = app.Run()
}
