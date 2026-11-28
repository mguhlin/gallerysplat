//go:build windows

package library

import "os/exec"

// CommandContext owns and cancels the worker process. Setup descendant cleanup
// remains a native Windows qualification item; pip runs only pinned binary wheels.
func configureFaceCommand(cmd *exec.Cmd) {}
