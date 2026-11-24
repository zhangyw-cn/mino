package cli

import (
	"os/exec"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

// cleanupStop interrupts the background process a test started and waits for
// the lock to be released. It never fails the test: the test is already over.
func cleanupStop(t *testing.T, root string) {
	t.Helper()
	st, err := runstate.ReadState(root)
	if err != nil {
		return
	}
	_ = runstate.SignalStop(st.Pid)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if l, err := runstate.Acquire(root); err == nil {
			l.Release()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Logf("background process %d did not stop", st.Pid)
}

// waitState polls the workspace state until ok is true and fails the test
// after three seconds.
func waitState(t *testing.T, root string, ok func(runstate.State) bool) runstate.State {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st, err := runstate.ReadState(root); err == nil && ok(st) {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("state for %s not ready after 3s", root)
	return runstate.State{}
}

// deadPid returns the pid of a process that has already exited.
func deadPid(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}
