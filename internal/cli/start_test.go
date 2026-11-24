package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

func TestStartServesInBackground(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("background tests use unix signals")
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
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })
	t.Cleanup(func() { cleanupStop(t, root) })
	if !strings.Contains(out.String(), st.URL) {
		t.Fatalf("stdout = %q, want %q", out.String(), st.URL)
	}
	resp, err := http.Get(st.URL + "api/meta")
	if err != nil {
		t.Fatalf("GET api/meta: %v", err)
	}
	resp.Body.Close()

	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("second start = %d, stderr %q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "already running at "+st.URL) {
		t.Fatalf("stdout = %q, want already running at %s", out.String(), st.URL)
	}
}

func TestStartOverwritesStaleState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("background tests use unix signals")
	}
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	stale := runstate.State{Pid: 999999, URL: "http://127.0.0.1:1/", StartedAt: "2026-11-24T21:30:12+08:00"}
	if err := runstate.WriteState(root, stale); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start over stale state = %d, stderr %q", code, errBuf.String())
	}
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" && s.Pid != stale.Pid })
	t.Cleanup(func() { cleanupStop(t, root) })
	if st.URL == stale.URL {
		t.Fatalf("state = %+v, want the stale URL replaced", st)
	}
}

func TestStartFailsOnPortInUse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("background tests use unix signals")
	}
	t.Setenv("MINO_TEST_AS_CLI", "1")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	root := t.TempDir()

	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root, "--port", strconv.Itoa(port)}, &out, &errBuf); code != 1 {
		t.Fatalf("start on a taken port = %d, want 1; stdout %q stderr %q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "start failed") {
		t.Fatalf("stderr = %q, want start failed", errBuf.String())
	}
	if _, err := runstate.ReadState(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("state after a failed start = %v, want removed", err)
	}
}

// A lock held by a concurrent starter whose state still shows a dead pid must
// not make start print that dead URL.
func TestStartIgnoresDeadState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("background tests use unix signals")
	}
	root := t.TempDir()
	if err := runstate.WriteState(root, runstate.State{
		Pid: deadPid(t), URL: "http://127.0.0.1:1/", Port: 1,
		StartedAt: "2026-11-24T21:30:12+08:00",
	}); err != nil {
		t.Fatal(err)
	}
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()

	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	if strings.Contains(out.String(), "http://127.0.0.1:1/") {
		t.Fatalf("stdout = %q, quoted the dead state's URL", out.String())
	}
	if !strings.Contains(out.String(), "already running") {
		t.Fatalf("stdout = %q, want already running", out.String())
	}
}

func TestOpenLogIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix permissions")
	}
	f, err := openLog(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("log mode = %v, want 0600", fi.Mode().Perm())
	}
}

// A concurrent start that finds the winner still booting must wait for its URL
// instead of reporting a running workspace with no URL at all.
func TestStartWaitsForTheUrlWhileAnotherStarts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("background tests use unix signals")
	}
	root := t.TempDir()
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	if err := runstate.WriteState(root, runstate.State{Pid: os.Getpid(), StartedAt: "2026-11-24T21:30:12+08:00"}); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = runstate.WriteState(root, runstate.State{
			Pid: os.Getpid(), URL: "http://127.0.0.1:9000/", Port: 9000,
			StartedAt: "2026-11-24T21:30:12+08:00",
		})
	}()

	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stderr %q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "http://127.0.0.1:9000/") {
		t.Fatalf("stdout = %q, want the booting instance's URL", out.String())
	}
}

// A status/stop probe holds the lock for microseconds. start must not mistake
// that probe for a running server and exit 0 having started nothing.
func TestStartSurvivesATransientLockProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("background tests use unix signals")
	}
	t.Setenv("MINO_TEST_AS_CLI", "1")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	probe, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(15 * time.Millisecond)
		_ = probe.Release()
	}()

	var out, errBuf bytes.Buffer
	if code := Main([]string{"start", root}, &out, &errBuf); code != 0 {
		t.Fatalf("start = %d, stdout %q, stderr %q", code, out.String(), errBuf.String())
	}
	t.Cleanup(func() { cleanupStop(t, root) })
	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })
	if !strings.Contains(out.String(), st.URL) {
		t.Fatalf("stdout = %q, want the started instance's URL %q", out.String(), st.URL)
	}
}
