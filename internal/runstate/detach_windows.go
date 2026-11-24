//go:build windows

package runstate

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// PlatformAttr starts the child in its own process group without a console.
// Windows has no graceful interrupt for another process, so the background
// process is ended outright by SignalStop.
func PlatformAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
}

// SignalStop ends a running mino. Windows cannot deliver SIGINT to another
// process, so this is not a graceful shutdown.
func SignalStop(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
