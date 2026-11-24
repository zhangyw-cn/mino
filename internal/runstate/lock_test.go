//go:build !windows

package runstate

import (
	"errors"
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
