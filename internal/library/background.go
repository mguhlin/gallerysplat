package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const BackgroundRevision = "034e2d884afbab897e10e78fc5bb566b29533fd6"
const BackgroundModel = "onnx-community/ormbg-ONNX"

var backgroundMu sync.Mutex
var backgroundFiles = map[string]struct {
	size int64
	hash string
}{
	"config.json":               {27, "d0b94ab052ace79177085c66a00a3f014a973edb09999cb0108bb01e65ded060"},
	"preprocessor_config.json":  {283, "ed502c6ea29c5fb8aafdafdc5bcf1657dfca09888ff753e5c358672ebcfd448d"},
	"onnx/model_quantized.onnx": {44315205, "ffbcae62a7b675d616e64cb392ee028786c4cf74f83596590fba13733ef00171"},
}

func BackgroundToolsDir() (string, error) {
	dir, e := os.UserCacheDir()
	return filepath.Join(dir, "gallerysplat", "background-model-v1"), e
}

func verifyBackgroundFile(path string, size int64, digest string) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() != size {
		return false
	}
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, size+1))
	return e == nil && n == size && hex.EncodeToString(h.Sum(nil)) == digest
}

func BackgroundToolsReady() bool {
	dir, e := BackgroundToolsDir()
	if e != nil {
		return false
	}
	for name, spec := range backgroundFiles {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || !info.Mode().IsRegular() || info.Size() != spec.size {
			return false
		}
	}
	return true
}

// SetupBackgroundTools downloads only fixed, hash-verified model assets.
// No media, filenames or catalog data is sent in these requests.
func SetupBackgroundTools(ctx context.Context) error {
	backgroundMu.Lock()
	defer backgroundMu.Unlock()
	dir, e := BackgroundToolsDir()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Join(dir, "onnx"), 0700); e != nil {
		return e
	}
	client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("model download requires HTTPS")
		}
		return nil
	}}
	for name, spec := range backgroundFiles {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if verifyBackgroundFile(path, spec.size, spec.hash) {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, "GET", "https://huggingface.co/"+BackgroundModel+"/resolve/"+BackgroundRevision+"/"+name, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "GallerySplat-model-setup")
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("download the optional cutout model: %w", err)
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return fmt.Errorf("model host returned HTTP %d", resp.StatusCode)
		}
		temp, err := os.CreateTemp(dir, "download-")
		if err != nil {
			resp.Body.Close()
			return err
		}
		h := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(temp, h), io.LimitReader(resp.Body, spec.size+1))
		resp.Body.Close()
		closeErr := temp.Close()
		if copyErr != nil || closeErr != nil || n != spec.size || hex.EncodeToString(h.Sum(nil)) != spec.hash {
			os.Remove(temp.Name())
			return errors.New("cutout model failed its size or checksum check; download rejected")
		}
		// Cache files are replaceable; they never contain library media.
		if e = os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
			os.Remove(temp.Name())
			return e
		}
		if e = os.Rename(temp.Name(), path); e != nil {
			os.Remove(temp.Name())
			return e
		}
	}
	return nil
}

func RemoveBackgroundTools() error {
	backgroundMu.Lock()
	defer backgroundMu.Unlock()
	dir, e := BackgroundToolsDir()
	if e != nil {
		return e
	}
	return os.RemoveAll(dir)
}

// BackgroundAsset accepts a fixed model member, never a renderer-supplied path.
func BackgroundAsset(name string) (*os.File, error) {
	spec, ok := backgroundFiles[name]
	if !ok {
		return nil, os.ErrNotExist
	}
	dir, e := BackgroundToolsDir()
	if e != nil {
		return nil, e
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if !verifyBackgroundFile(path, spec.size, spec.hash) {
		return nil, errors.New("download the optional background model first")
	}
	return os.Open(path)
}
