//go:build !windows

package runstate

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// PlatformAttr detaches a spawned process from the terminal's session, so it
// survives the shell prompt returning and does not receive the terminal's
// Ctrl+C.
func PlatformAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// SignalStop asks a running mino to shut down gracefully.
func SignalStop(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(syscall.SIGINT)
}

// ProcessAlive reports whether pid names a running process.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := unix.Kill(pid, 0)
	return err == nil || errors.Is(err, unix.EPERM)
}
