// Package cli parses the mino command line and runs its subcommands.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

// Waits are package variables so tests can shorten them.
var (
	// publishWait is how long a reader waits for a starting process to
	// publish its state.
	publishWait = 2 * time.Second
	// readyWait is how long start waits for its child to report a URL.
	readyWait = 10 * time.Second
	// stopWait is how long stop waits for its target to release the lock.
	stopWait = 10 * time.Second
)

// target is one workspace invocation: dir as the user typed it (for messages),
// root as the resolved absolute path (for the runtime directory), and port
// from --port or -1 when the flag was not given.
type target struct {
	dir  string
	root string
	port int
}

// Main runs one command line without the program name and returns the process
// exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "serve":
		return runServe(args[1:], stdout, stderr)
	case "start":
		return runStart(args[1:], stdout, stderr)
	case "stop":
		return runStop(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "mino: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

// runtimeError reports a failure that is not a usage error (a bad directory,
// for example) as one line with exit 1.
func runtimeError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "mino: %v\n", err)
	return 1
}

func runServe(args []string, stdout, stderr io.Writer) int {
	dir, port, err := parseRootPort(args)
	if err != nil {
		return usageOrError(stdout, stderr, err)
	}
	t, err := targetFromRootPort(dir, port)
	if err != nil {
		return runtimeError(stderr, err)
	}
	if err := serve(context.Background(), t, stdout, stderr); err != nil {
		return runtimeError(stderr, err)
	}
	return 0
}

func runStart(args []string, stdout, stderr io.Writer) int {
	dir, port, err := parseRootPort(args)
	if err != nil {
		return usageOrError(stdout, stderr, err)
	}
	t, err := targetFromRootPort(dir, port)
	if err != nil {
		return runtimeError(stderr, err)
	}
	return start(t, stdout, stderr)
}

func runStop(args []string, stdout, stderr io.Writer) int {
	dir, err := parseRoot(args)
	if err != nil {
		return usageOrError(stdout, stderr, err)
	}
	t, err := targetFromRoot(dir)
	if err != nil {
		return runtimeError(stderr, err)
	}
	return stop(t, stdout, stderr)
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	dir, err := parseRoot(args)
	if err != nil {
		return usageOrError(stdout, stderr, err)
	}
	t, err := targetFromRoot(dir)
	if err != nil {
		return runtimeError(stderr, err)
	}
	return status(t, stdout, stderr)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: mino <command> [dir] [--port N]

commands:
  serve   run in the foreground until interrupted
  start   run in the background and print the URL
  stop    stop the background process for the workspace
  status  report whether the workspace is running
  help    show this message

The directory defaults to the current directory. --port overrides the
configured port for this run only.
`)
}

func usageError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "mino: %v\n\n", err)
	usage(stderr)
	return 2
}

// usageOrError treats `-h` and `--help` after a subcommand as the help text,
// the way the top-level command does.
func usageOrError(stdout, stderr io.Writer, err error) int {
	if errors.Is(err, flag.ErrHelp) {
		usage(stdout)
		return 0
	}
	return usageError(stderr, err)
}

// parseRootPort parses `[dir] [--port N]` for serve and start. The directory
// may come before or after the flags; port is -1 when --port was not given.
func parseRootPort(args []string) (string, int, error) {
	fs := flag.NewFlagSet("mino serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.Int("port", -1, "")

	dir := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		dir = args[0]
		args = args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return "", 0, err
	}
	given := false
	fs.Visit(func(*flag.Flag) { given = true })
	if given && (*port < 0 || *port > 65535) {
		return "", 0, fmt.Errorf("port must be 0 to 65535")
	}
	if dir == "" {
		if fs.NArg() > 1 {
			return "", 0, fmt.Errorf("unexpected argument %q", fs.Arg(1))
		}
		if fs.NArg() == 1 {
			dir = fs.Arg(0)
		} else {
			dir = "."
		}
	} else if fs.NArg() > 0 {
		return "", 0, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return dir, *port, nil
}

// parseRoot parses the single optional directory of stop and status.
func parseRoot(args []string) (string, error) {
	fs := flag.NewFlagSet("mino", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if fs.NArg() > 1 {
		return "", fmt.Errorf("unexpected argument %q", fs.Arg(1))
	}
	if fs.NArg() == 1 {
		return fs.Arg(0), nil
	}
	return ".", nil
}

// resolveRoot requires an existing directory and resolves symlinks, so two
// paths to the same workspace share one lock.
func resolveRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("root must be an existing directory: %s", abs)
		}
		return "", fmt.Errorf("root %s: %w", abs, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("root must be an existing directory: %s", abs)
	}
	return filepath.EvalSymlinks(abs)
}

// resolveAnyRoot resolves symlinks when it can. stop and status do not require
// the directory to exist: a missing one simply has no runtime state.
func resolveAnyRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real, nil
	}
	return abs, nil
}

// acquireSettled takes the workspace lock, retrying briefly while another
// process holds it. status and stop probes hold the lock for microseconds, so
// one failed attempt does not prove that a server is running.
func acquireSettled(root string) (*runstate.Lock, error) {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		var l *runstate.Lock
		if l, err = runstate.Acquire(root); err == nil {
			return l, nil
		}
		if !errors.Is(err, runstate.ErrHeld) {
			return nil, err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, err
}

// waitLiveState waits up to within for a state whose pid is alive. A starting
// process holds the lock before it publishes, so stop waits briefly instead of
// reporting the workspace as unreadable.
func waitLiveState(root string, within time.Duration) (runstate.State, bool) {
	deadline := time.Now().Add(within)
	for {
		if st, ok := liveState(root); ok {
			return st, true
		}
		if time.Now().After(deadline) {
			return runstate.State{}, false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// liveState reads the workspace state for a caller that could not take the
// lock. ok is false when the file is missing, unreadable, or names a process
// that is no longer alive: a crashed run's leftovers are not evidence that the
// current lock holder has published its own state yet.
func liveState(root string) (runstate.State, bool) {
	st, err := runstate.ReadState(root)
	if err != nil || !runstate.ProcessAlive(st.Pid) {
		return runstate.State{}, false
	}
	return st, true
}

func targetFromRootPort(dir string, port int) (target, error) {
	root, err := resolveRoot(dir)
	if err != nil {
		return target{}, err
	}
	return target{dir: dir, root: root, port: port}, nil
}

func targetFromRoot(dir string) (target, error) {
	root, err := resolveAnyRoot(dir)
	if err != nil {
		return target{}, err
	}
	return target{dir: dir, root: root, port: -1}, nil
}
