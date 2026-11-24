package runstate

import (
	"errors"
	"io/fs"
	"os"
)

var (
	// ErrHeld means a live mino process already holds the workspace lock.
	ErrHeld = errors.New("workspace already running")
	// ErrNoLock means the workspace never ran: there is no lock file to open.
	ErrNoLock = errors.New("no lock file")
)

// Lock is an exclusive OS file lock on one workspace. The kernel releases it
// when the process exits, so a crash cannot leave the workspace locked.
type Lock struct {
	f *os.File
}

// Acquire takes the workspace lock, creating the runtime directory when
// needed. It reports ErrHeld instead of waiting when another process holds it.
func Acquire(root string) (*Lock, error) {
	if err := os.MkdirAll(Dir(root), 0o700); err != nil {
		return nil, err
	}
	return openLock(LockPath(root), true)
}

// Open takes the workspace lock without creating anything. A workspace that
// never ran has no lock file and is reported as ErrNoLock; a live holder is
// reported as ErrHeld.
func Open(root string) (*Lock, error) {
	return openLock(LockPath(root), false)
}

func openLock(path string, create bool) (*Lock, error) {
	// Probing an existing lock needs no write access: flock and LockFileEx
	// both accept a read-only handle, so status/stop work on read-only mounts.
	flags := os.O_RDONLY
	if create {
		flags = os.O_RDWR | os.O_CREATE
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		if !create && errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNoLock
		}
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Lock{f: f}, nil
}

// Release unlocks and closes the lock file. It is safe on a nil receiver.
func (l *Lock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	err := unlockFile(l.f)
	if cerr := l.f.Close(); err == nil {
		err = cerr
	}
	l.f = nil
	return err
}
