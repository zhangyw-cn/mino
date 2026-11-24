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
	if l, err := runstate.Acquire(t.root); err == nil {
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

	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()

	for {
		select {
		case <-ticker.C:
			if st, err := runstate.ReadState(t.root); err == nil && st.Pid == cmd.Process.Pid && st.URL != "" {
				fmt.Fprintln(stdout, st.URL)
				return 0
			}
		case <-waitErr:
			return startFailed(t, stdout, stderr)
		case <-timeout.C:
			fmt.Fprintf(stderr, "mino: still starting; check with: mino status %s (log: %s)\n", t.dir, runstate.LogPath(t.root))
			return 1
		}
	}
}

// startFailed decides what a child that exited before reporting a URL means.
func startFailed(t target, stdout, stderr io.Writer) int {
	l, err := runstate.Acquire(t.root)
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
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st, err := runstate.ReadState(t.root); err == nil && st.URL != "" {
			fmt.Fprintln(stdout, st.URL)
			return 0
		}
		time.Sleep(50 * time.Millisecond)
	}
	fmt.Fprintln(stdout, "mino: already running")
	return 0
}

// reportRunning prints the URL of the process that already serves the
// workspace.
func reportRunning(t target, stdout io.Writer) {
	st, err := runstate.ReadState(t.root)
	if err != nil || st.URL == "" {
		fmt.Fprintln(stdout, "mino: already running")
		return
	}
	msg := fmt.Sprintf("mino: already running at %s", st.URL)
	if t.port >= 0 && t.port != st.Port {
		msg += fmt.Sprintf(" (requested --port %d ignored)", t.port)
	}
	fmt.Fprintln(stdout, msg)
}

// openLog opens the background process log for appending.
func openLog(root string) (*os.File, error) {
	if err := os.MkdirAll(runstate.Dir(root), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(runstate.LogPath(root), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
}
