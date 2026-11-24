// Package cli parses the mino command line and runs its subcommands.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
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
		t, err := targetFromRootPort(args[1:])
		if err != nil {
			return usageOrError(stdout, stderr, err)
		}
		if err := serve(context.Background(), t, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "mino: %v\n", err)
			return 1
		}
		return 0
	case "start":
		t, err := targetFromRootPort(args[1:])
		if err != nil {
			return usageOrError(stdout, stderr, err)
		}
		return start(t, stdout, stderr)
	case "stop":
		t, err := targetFromRoot(args[1:])
		if err != nil {
			return usageOrError(stdout, stderr, err)
		}
		return stop(t, stdout, stderr)
	case "status":
		t, err := targetFromRoot(args[1:])
		if err != nil {
			return usageOrError(stdout, stderr, err)
		}
		return status(t, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "mino: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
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
	if err != nil || !info.IsDir() {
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

func targetFromRootPort(args []string) (target, error) {
	dir, port, err := parseRootPort(args)
	if err != nil {
		return target{}, err
	}
	root, err := resolveRoot(dir)
	if err != nil {
		return target{}, err
	}
	return target{dir: dir, root: root, port: port}, nil
}

func targetFromRoot(args []string) (target, error) {
	dir, err := parseRoot(args)
	if err != nil {
		return target{}, err
	}
	root, err := resolveAnyRoot(dir)
	if err != nil {
		return target{}, err
	}
	return target{dir: dir, root: root, port: -1}, nil
}
