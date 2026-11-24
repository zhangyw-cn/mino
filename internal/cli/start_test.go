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
