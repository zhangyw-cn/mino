//go:build !windows

package runstate

import (
	"os"
	"syscall"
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
