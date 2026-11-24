package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

// start launches the workbench as a detached child process and returns once
// the child reports its URL. When the workspace already has a live process it
// prints that process's URL instead of starting another one.
func start(t target, stdout, stderr io.Writer) int {
	if l, err := acquireSettled(t.root); err == nil {
		// The lock was free, so any state file is a crashed run's leftover.
		_ = runstate.RemoveState(t.root)
		l.Release()
	} else if errors.Is(err, runstate.ErrHeld) {
		reportRunning(t, stdout)
		return 0
	} else {
		fmt.Fprintf(stderr, "mino: %v\n", err)
		return 1
	}

	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "mino: %v\n", err)
		return 1
	}
	args := []string{"serve", t.root}
	if t.port >= 0 {
		args = append(args, "--port", strconv.Itoa(t.port))
	}

	logFile, err := openLog(t.root)
	if err != nil {
		fmt.Fprintf(stderr, "mino: %v\n", err)
		return 1
	}
	defer logFile.Close()
	fmt.Fprintf(logFile, "=== %s serve %s ===\n", time.Now().Format(time.RFC3339), t.root)

	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), "MINO_DAEMON=1")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = runstate.PlatformAttr()
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "mino: %v\n", err)
		return 1
	}

	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()

	url, outcome := awaitStart(t.root, cmd.Process.Pid, readyWait, waitErr)
	switch outcome {
	case startReady:
		fmt.Fprintln(stdout, url)
		return 0
	case startChildExited:
		return startFailed(t, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "mino: still starting; check with: mino status %q (log: %s)\n", t.dir, runstate.LogPath(t.root))
		return 1
	}
}

// startOutcome is how awaitStart's wait ended.
type startOutcome int

const (
	startReady startOutcome = iota
	startChildExited
	startTimedOut
)

// awaitStart waits for the child to publish its URL in the workspace state,
// for the child to exit, or for the timeout.
func awaitStart(root string, pid int, timeout time.Duration, exited <-chan error) (string, startOutcome) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ticker.C:
			if st, err := runstate.ReadState(root); err == nil && st.Pid == pid && st.URL != "" {
				return st.URL, startReady
			}
		case <-exited:
			return "", startChildExited
		case <-timer.C:
			return "", startTimedOut
		}
	}
}

// startFailed decides what a child that exited before reporting a URL means.
func startFailed(t target, stdout, stderr io.Writer) int {
	l, err := acquireSettled(t.root)
	if err == nil {
		// No live process: the child died while starting.
		l.Release()
		fmt.Fprintf(stderr, "mino: start failed; see %s\n", runstate.LogPath(t.root))
		return 1
	}
	if !errors.Is(err, runstate.ErrHeld) {
		fmt.Fprintf(stderr, "mino: %v\n", err)
		return 1
	}
	// A concurrent start won the lock; wait for its URL.
	st, ok := waitForURL(t.root, publishWait)
	return reportExistingURL(t, st, ok, stdout)
}

// reportRunning prints the URL of the process that already serves the
// workspace, waiting briefly for a process that is still booting to publish it.
func reportRunning(t target, stdout io.Writer) {
	st, ok := waitForURL(t.root, publishWait)
	reportExistingURL(t, st, ok, stdout)
}

// reportExistingURL prints the URL of an already-running workspace and always
// succeeds: the workspace is running either way.
func reportExistingURL(t target, st runstate.State, ok bool, stdout io.Writer) int {
	if !ok {
		fmt.Fprintln(stdout, "mino: already running")
		return 0
	}
	if st.URL == "" {
		fmt.Fprintf(stdout, "mino: already running; try: mino status %q\n", t.dir)
		return 0
	}
	msg := fmt.Sprintf("mino: already running at %s", st.URL)
	if t.port > 0 && t.port != st.Port {
		msg += fmt.Sprintf(" (requested --port %d ignored)", t.port)
	}
	fmt.Fprintln(stdout, msg)
	return 0
}

// waitForURL polls the live state until it carries a URL or the deadline
// passes. A holder that has just taken the lock may not have published its
// state yet, so a missing state is retried until the deadline too.
func waitForURL(root string, within time.Duration) (runstate.State, bool) {
	deadline := time.Now().Add(within)
	var last runstate.State
	live := false
	for {
		if st, ok := liveState(root); ok {
			last, live = st, true
			if st.URL != "" || time.Now().After(deadline) {
				return st, true
			}
		} else if time.Now().After(deadline) {
			return last, live
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// openLog opens the background process log for appending.
func openLog(root string) (*os.File, error) {
	if err := os.MkdirAll(runstate.Dir(root), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(runstate.LogPath(root), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
}
