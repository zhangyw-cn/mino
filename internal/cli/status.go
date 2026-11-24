package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

// status reports whether the workspace has a live mino and, when it does, the
// pid and URL from the state file.
func status(t target, stdout, stderr io.Writer) int {
	l, err := runstate.Open(t.root)
	if err != nil {
		if errors.Is(err, runstate.ErrNoLock) {
			fmt.Fprintf(stdout, "not running %s\n", t.dir)
			return 1
		}
		if !errors.Is(err, runstate.ErrHeld) {
			fmt.Fprintf(stderr, "mino: %v\n", err)
			return 1
		}
		st, err := runstate.ReadState(t.root)
		if err != nil {
			fmt.Fprintln(stdout, "running (pid unknown)")
			return 0
		}
		fmt.Fprintln(stdout, statusLine(st))
		return 0
	}
	// We took the lock, so no process is serving the workspace.
	_ = l.Release()
	fmt.Fprintf(stdout, "not running %s\n", t.dir)
	return 1
}

func statusLine(s runstate.State) string {
	if s.URL == "" {
		return fmt.Sprintf("running (pid %d) starting since %s", s.Pid, s.StartedAt)
	}
	return fmt.Sprintf("running (pid %d) %s since %s", s.Pid, s.URL, s.StartedAt)
}
