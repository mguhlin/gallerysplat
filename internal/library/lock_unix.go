//go:build linux || darwin

package library

import (
	"os"
	"syscall"
)

func lockWriter(f *os.File) error   { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) }
func unlockWriter(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }
