package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	if code := Main([]string{"serve", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "already running") {
		t.Fatalf("serve on a running workspace = %d, stderr %q; want 1 and already running", code, errBuf.String())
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
	oldWait := publishWait
	publishWait = 100 * time.Millisecond
	t.Cleanup(func() { publishWait = oldWait })
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "still starting") {
		t.Fatalf("stop = %d, stderr %q; want still starting", code, errBuf.String())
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
	oldWait := publishWait
	publishWait = 100 * time.Millisecond
	t.Cleanup(func() { publishWait = oldWait })
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "still starting") {
		t.Fatalf("stop = %d, stderr %q; want still starting", code, errBuf.String())
	}
}

// stop must wait for a starting process to publish its state, then stop it.
func TestStopWaitsForAStartingProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	root := t.TempDir()
	fake := exec.Command("sleep", "30")
	if err := fake.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fake.Process.Kill() }()

	holding := make(chan struct{})
	go func() {
		l, err := runstate.Acquire(root)
		if err != nil {
			return
		}
		close(holding)
		time.Sleep(100 * time.Millisecond)
		_ = runstate.WriteState(root, runstate.State{
			Pid: fake.Process.Pid, URL: "http://127.0.0.1:1/", Port: 1,
			StartedAt: "2026-11-24T21:30:12+08:00",
		})
		_ = fake.Wait()
		_ = runstate.RemoveState(root)
		l.Release()
	}()
	<-holding

	var out, errBuf bytes.Buffer
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "stopped") {
		t.Fatalf("stop during startup = %d, stdout %q, stderr %q", code, out.String(), errBuf.String())
	}
}

// stop must give up when the lock is still held after its wait budget.
func TestStopGivesUpWhenTheProcessDoesNotExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	root := t.TempDir()
	fake := exec.Command("sleep", "30")
	if err := fake.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fake.Process.Kill() }()
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	if err := runstate.WriteState(root, runstate.State{
		Pid: fake.Process.Pid, URL: "http://127.0.0.1:1/", Port: 1,
		StartedAt: "2026-11-24T21:30:12+08:00",
	}); err != nil {
		t.Fatal(err)
	}
	oldWait := stopWait
	stopWait = 100 * time.Millisecond
	t.Cleanup(func() { stopWait = oldWait })

	var out, errBuf bytes.Buffer
	if code := Main([]string{"stop", root}, &out, &errBuf); code != 1 || !strings.Contains(errBuf.String(), "did not stop") {
		t.Fatalf("stop = %d, stderr %q; want did not stop", code, errBuf.String())
	}
}

func TestStartAndStopThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses unix signals")
	}
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	t.Cleanup(func() { cleanupStop(t, root) })
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })

	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"start", link}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "already running at "+st.URL) {
		t.Fatalf("start via symlink = %d, stdout %q; want the running URL", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"stop", link}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "stopped") {
		t.Fatalf("stop via symlink = %d, stdout %q, stderr %q", code, out.String(), errBuf.String())
	}
}
