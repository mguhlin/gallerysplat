package library

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed faceassets/*.py faceassets/*.txt
var faceAssets embed.FS

const faceVersion = "yunet2023-sface2021-thumbnail-v1"

func FaceToolsDir() (string, error) {
	p, e := os.UserCacheDir()
	return filepath.Join(p, "gallerysplat", "face-tools-v1"), e
}
func FaceToolsPython() (string, error) {
	p, e := FaceToolsDir()
	if e != nil {
		return "", e
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(p, "venv", "Scripts", "python.exe"), nil
	}
	return filepath.Join(p, "venv", "bin", "python"), nil
}
func FaceToolsReady() bool {
	root, e := FaceToolsDir()
	if e != nil {
		return false
	}
	python, e := FaceToolsPython()
	if e != nil {
		return false
	}
	for _, p := range []string{python, filepath.Join(root, "ready.json"), filepath.Join(root, "yunet.onnx"), filepath.Join(root, "sface.onnx")} {
		if s, e := os.Stat(p); e != nil || !s.Mode().IsRegular() {
			return false
		}
	}
	return true
}
func faceEnvironment() []string {
	out := []string{"PYTHONNOUSERSITE=1", "OMP_NUM_THREADS=2", "OPENCV_LOG_LEVEL=ERROR"}
	for _, k := range []string{"PATH", "HOME", "USERPROFILE", "SYSTEMROOT", "WINDIR", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL"} {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}
func SetupFaceTools(ctx context.Context, report func(Progress)) error {
	python := helper("python3")
	if python == "" {
		python = helper("python")
	}
	if python == "" {
		return errors.New("install Python 3.10–3.13 to enable optional face tools; ordinary browsing does not need it")
	}
	root, e := FaceToolsDir()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	assets, e := os.MkdirTemp("", "gallerysplat-face-setup-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(assets)
	for _, name := range []string{"setup.py", "requirements.txt", "YUNET-LICENSE.txt", "SFACE-LICENSE.txt"} {
		b, e := faceAssets.ReadFile("faceassets/" + name)
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(assets, name), b, 0600); e != nil {
			return e
		}
	}
	cmd := exec.CommandContext(ctx, python, "-I", "-u", filepath.Join(assets, "setup.py"), root, assets)
	configureFaceCommand(cmd)
	cmd.Env = faceEnvironment()
	cmd.WaitDelay = 3 * time.Second
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		return e
	}
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 4096), 64*1024)
	last := "Could not set up optional face tools. Check Python and internet access."
	for scan.Scan() {
		var v struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(scan.Bytes(), &v) == nil && v.Message != "" {
			last = v.Message
			if report != nil {
				report(Progress{Running: true, Kind: "face-setup", Message: last})
			}
		}
	}
	if e = cmd.Wait(); e != nil {
		return errors.New(last)
	}
	return scan.Err()
}
func RemoveFaceTools() error {
	root, e := FaceToolsDir()
	if e != nil {
		return e
	}
	parent, e := os.OpenRoot(filepath.Dir(root))
	if e != nil {
		return e
	}
	defer parent.Close()
	return parent.RemoveAll(filepath.Base(root))
}

// A process owns one offline model instance. Input/output lines are strictly bounded.
type faceWorker struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Scanner
	cancel context.CancelFunc
}

func startFaceWorker(ctx context.Context) (*faceWorker, error) {
	if !FaceToolsReady() {
		return nil, errors.New("set up the optional local face tools first")
	}
	python, e := FaceToolsPython()
	if e != nil {
		return nil, e
	}
	root, _ := FaceToolsDir()
	script, e := faceAssets.ReadFile("faceassets/worker.py")
	if e != nil {
		return nil, e
	}
	child, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(child, python, "-I", "-u", "-c", string(script), root)
	configureFaceCommand(cmd)
	cmd.Env = faceEnvironment()
	cmd.WaitDelay = 2 * time.Second
	input, e := cmd.StdinPipe()
	if e != nil {
		cancel()
		return nil, e
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		input.Close()
		cancel()
		return nil, e
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		input.Close()
		cancel()
		return nil, e
	}
	scan := bufio.NewScanner(output)
	scan.Buffer(make([]byte, 65536), 2*1024*1024)
	w := &faceWorker{cmd: cmd, input: input, output: scan, cancel: cancel}
	timer := time.AfterFunc(45*time.Second, cancel)
	defer timer.Stop()
	if !scan.Scan() || !strings.Contains(scan.Text(), `"ready": true`) {
		w.close()
		return nil, errors.New("local face tools could not start; retry setup or check the model files")
	}
	return w, nil
}
func (w *faceWorker) close() { w.cancel(); w.input.Close(); _ = w.cmd.Wait() }
