//go:build !windows

package runstate

import (
	"errors"
	"os"
	"testing"
)

func TestAcquireIsExclusive(t *testing.T) {
	root := t.TempDir()
	l1, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(root); !errors.Is(err, ErrHeld) {
		t.Fatalf("second Acquire = %v, want ErrHeld", err)
	}
	if _, err := Open(root); !errors.Is(err, ErrHeld) {
		t.Fatalf("Open while held = %v, want ErrHeld", err)
	}
	if err := l1.Release(); err != nil {
		t.Fatal(err)
	}
	l2, err := Acquire(root)
	if err != nil {
		t.Fatalf("Acquire after release: %v", err)
	}
	l2.Release()
}

func TestOpenWithoutLockFile(t *testing.T) {
	if _, err := Open(t.TempDir()); !errors.Is(err, ErrNoLock) {
		t.Fatalf("Open = %v, want ErrNoLock", err)
	}
}

func TestOpenWhenFree(t *testing.T) {
	root := t.TempDir()
	l1, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	l1.Release()
	l2, err := Open(root)
	if err != nil {
		t.Fatalf("Open after release: %v", err)
	}
	l2.Release()
}

func TestRuntimeFilesArePrivate(t *testing.T) {
	root := t.TempDir()
	l, err := Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	if fi, err := os.Stat(Dir(root)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("run dir mode = %v, want 0700", fi.Mode().Perm())
	}
	if fi, err := os.Stat(LockPath(root)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("lock mode = %v, want 0600", fi.Mode().Perm())
	}
	if err := WriteState(root, State{Pid: 1}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(StatePath(root)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("state mode = %v, want 0600", fi.Mode().Perm())
	}
}
