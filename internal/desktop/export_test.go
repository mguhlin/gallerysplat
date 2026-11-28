package desktop

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppOnlyExport(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "app")
	if e := os.WriteFile(exe, []byte("synthetic executable"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.MkdirAll(filepath.Join(root, "data"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "data", "PRIVATE-FAMILY-MEDIA"), []byte("must never export"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, target := range []string{"linux", "windows", "darwin"} {
		out := filepath.Join(root, target+".zip")
		if e := ExportApp(exe, out, target, "amd64"); e != nil {
			t.Fatal(e)
		}
		z, e := zip.OpenReader(out)
		if e != nil {
			t.Fatal(e)
		}
		empty := false
		binary := false
		for _, f := range z.File {
			if strings.Contains(f.Name, "PRIVATE") {
				t.Fatal("exported family data")
			}
			if strings.Contains(f.Name, "/data/") {
				if !strings.HasSuffix(f.Name, "/data/") {
					t.Fatal("non-empty data directory")
				}
				empty = true
			}
			if strings.HasSuffix(f.Name, "/GallerySplat") || strings.HasSuffix(f.Name, "/GallerySplat.exe") {
				r, e := f.Open()
				if e != nil {
					t.Fatal(e)
				}
				b, e := io.ReadAll(r)
				r.Close()
				if e != nil || string(b) != "synthetic executable" {
					t.Fatal("binary changed", e)
				}
				binary = true
			}
		}
		z.Close()
		if !empty || !binary {
			t.Fatal("missing portable components")
		}
		if e = ExportApp(exe, out, target, "amd64"); e == nil {
			t.Fatal("overwrote an existing export")
		}
	}
}
