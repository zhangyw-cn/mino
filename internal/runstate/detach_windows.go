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

// stillActive is STILL_ACTIVE from minwinbase.h, which x/sys/windows does not
// export.
const stillActive = 259

// ProcessAlive reports whether pid names a running process.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}
