package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

// stop interrupts the workspace's background process and waits until the lock
// is released. Stopping a workspace that is not running succeeds.
func stop(t target, stdout, stderr io.Writer) int {
	l, err := runstate.Open(t.root)
	if err != nil {
		if errors.Is(err, runstate.ErrNoLock) {
			fmt.Fprintf(stdout, "not running %s\n", t.dir)
			return 0
		}
		if !errors.Is(err, runstate.ErrHeld) {
			fmt.Fprintf(stderr, "mino: %v\n", err)
			return 1
		}
		st, ok := liveState(t.root)
		if !ok || !runstate.ProcessAlive(st.Pid) {
			fmt.Fprintf(stderr, "mino: cannot read state for %s; stop it manually\n", t.dir)
			return 1
		}
		if err := runstate.SignalStop(st.Pid); err != nil && runstate.ProcessAlive(st.Pid) {
			fmt.Fprintf(stderr, "mino: %v\n", err)
			return 1
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			l, err := runstate.Open(t.root)
			if err == nil {
				_ = runstate.RemoveState(t.root)
				_ = l.Release()
				fmt.Fprintf(stdout, "stopped %s (pid %d)\n", t.dir, st.Pid)
				return 0
			}
			if !errors.Is(err, runstate.ErrHeld) {
				fmt.Fprintf(stderr, "mino: %v\n", err)
				return 1
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Fprintf(stderr, "mino: did not stop %s (pid %d); kill it manually\n", t.dir, st.Pid)
		return 1
	}
	// We took the lock: nothing is running, only a stale state may be left.
	_ = runstate.RemoveState(t.root)
	_ = l.Release()
	fmt.Fprintf(stdout, "not running %s\n", t.dir)
	return 0
}
