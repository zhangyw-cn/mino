package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

func TestStatusLine(t *testing.T) {
	if got, want := statusLine(runstate.State{Pid: 7, StartedAt: "2026-11-24T21:30:12+08:00"}),
		"running (pid 7) starting since 2026-11-24T21:30:12+08:00"; got != want {
		t.Fatalf("statusLine = %q, want %q", got, want)
	}
	if got, want := statusLine(runstate.State{Pid: 7, URL: "http://127.0.0.1:9000/", StartedAt: "2026-11-24T21:30:12+08:00"}),
		"running (pid 7) http://127.0.0.1:9000/ since 2026-11-24T21:30:12+08:00"; got != want {
		t.Fatalf("statusLine = %q, want %q", got, want)
	}
}

func TestStopAndStatusLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	t.Cleanup(func() { cleanupStop(t, root) })
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })

	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"status", root}, &out, &errBuf); code != 0 ||
		!strings.Contains(out.String(), fmt.Sprintf("running (pid %d)", st.Pid)) {
		t.Fatalf("status = %d, stdout %q", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "stopped") {
		t.Fatalf("stop = %d, stdout %q, stderr %q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"status", root}, &out, &errBuf); code != 1 || !strings.Contains(out.String(), "not running") {
		t.Fatalf("status after stop = %d, stdout %q", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "not running") {
		t.Fatalf("stop again = %d, stdout %q", code, out.String())
	}
}

func TestStatusAndStopWhenStateMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	root := t.TempDir()
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	var out, errBuf bytes.Buffer
	if code := Main([]string{"status", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "running (pid unknown)") {
		t.Fatalf("status = %d, stdout %q", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "cannot read state") {
		t.Fatalf("stop = %d, stderr %q", code, errBuf.String())
	}
}

func TestStatusThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	t.Cleanup(func() { cleanupStop(t, root) })
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"status", link}, &out, &errBuf); code != 0 ||
		!strings.Contains(out.String(), fmt.Sprintf("running (pid %d)", st.Pid)) {
		t.Fatalf("status via symlink = %d, stdout %q", code, out.String())
	}
}

// A lock held by a starting process whose state still names a dead pid must
// not make status print that pid or make stop signal it.
func TestStatusAndStopIgnoreDeadState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	root := t.TempDir()
	dead := deadPid(t)
	stale := runstate.State{Pid: dead, URL: "http://127.0.0.1:1/", Port: 1, StartedAt: "2026-11-24T21:30:12+08:00"}
	if err := runstate.WriteState(root, stale); err != nil {
		t.Fatal(err)
	}
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()

	var out, errBuf bytes.Buffer
	if code := Main([]string{"status", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "running (pid unknown)") {
		t.Fatalf("status = %d, stdout %q; want running (pid unknown)", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "cannot read state") {
		t.Fatalf("stop = %d, stderr %q; want cannot read state", code, errBuf.String())
	}
}
