package runstate

import (
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPaths(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "w")
	if got, want := Dir(root), filepath.Join(root, ".mino", "run"); got != want {
		t.Fatalf("Dir = %q, want %q", got, want)
	}
	if got, want := LockPath(root), filepath.Join(Dir(root), "lock"); got != want {
		t.Fatalf("LockPath = %q, want %q", got, want)
	}
	if got, want := StatePath(root), filepath.Join(Dir(root), "state.json"); got != want {
		t.Fatalf("StatePath = %q, want %q", got, want)
	}
	if got, want := LogPath(root), filepath.Join(Dir(root), "mino.log"); got != want {
		t.Fatalf("LogPath = %q, want %q", got, want)
	}
}

func TestStateRoundTrip(t *testing.T) {
	root := t.TempDir()
	want := State{Pid: 123, URL: "http://127.0.0.1:52341/", Host: "127.0.0.1", Port: 52341,
		StartedAt: "2026-11-24T21:30:12+08:00"}
	if err := WriteState(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadState(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadState = %+v, want %+v", got, want)
	}
}

func TestReadStateMissing(t *testing.T) {
	if _, err := ReadState(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadState error = %v, want fs.ErrNotExist", err)
	}
}

func TestRemoveStateIgnoresMissing(t *testing.T) {
	root := t.TempDir()
	if err := RemoveState(root); err != nil {
		t.Fatal(err)
	}
	if err := RemoveState(root); err != nil {
		t.Fatal(err)
	}
}
