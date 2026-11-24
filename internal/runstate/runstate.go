// Package runstate owns the per-workspace runtime directory: the lock that
// keeps one mino per workspace, the state file the CLI reads, and the paths
// of the files a background process leaves behind.
package runstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// State is written by the process that holds the workspace lock and read by
// `mino status`, `mino stop`, and a starting parent waiting for its child.
type State struct {
	Pid       int    `json:"pid"`
	URL       string `json:"url"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	StartedAt string `json:"started_at"`
}

// Dir returns the runtime directory for a workspace.
func Dir(root string) string {
	return filepath.Join(root, ".mino", "run")
}

// LockPath returns the file the workspace lock is taken on.
func LockPath(root string) string {
	return filepath.Join(Dir(root), "lock")
}

// StatePath returns the runtime state file.
func StatePath(root string) string {
	return filepath.Join(Dir(root), "state.json")
}

// LogPath returns the file that captures a background process's output.
func LogPath(root string) string {
	return filepath.Join(Dir(root), "mino.log")
}

// ReadState reads the state file. A missing file is reported as fs.ErrNotExist.
func ReadState(root string) (State, error) {
	b, err := os.ReadFile(StatePath(root))
	if err != nil {
		return State{}, fmt.Errorf("read state: %w", err)
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, fmt.Errorf("read state: %w", err)
	}
	return s, nil
}

// WriteState atomically replaces the state file, creating the runtime
// directory when needed.
func WriteState(root string, s State) error {
	dir := Dir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, StatePath(root)); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// RemoveState deletes the state file. A missing file is not an error.
func RemoveState(root string) error {
	if err := os.Remove(StatePath(root)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
