package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

func TestParseRootPort(t *testing.T) {
	cases := []struct {
		args []string
		dir  string
		port int
		bad  bool
	}{
		{[]string{}, ".", -1, false},
		{[]string{"./x"}, "./x", -1, false},
		{[]string{"./x", "--port", "9000"}, "./x", 9000, false},
		{[]string{"--port=9000", "./x"}, "./x", 9000, false},
		{[]string{"--port", "9000"}, ".", 9000, false},
		{[]string{"./x", "y"}, "", 0, true},
		{[]string{"--nope"}, "", 0, true},
		{[]string{"--port", "70000"}, "", 0, true},
		{[]string{"--port=-5"}, "", 0, true},
		{[]string{"--port=-1"}, "", 0, true},
		{[]string{"--port", "65535"}, ".", 65535, false},
	}
	for _, c := range cases {
		dir, port, err := parseRootPort(c.args)
		if c.bad {
			if err == nil {
				t.Errorf("parseRootPort(%q) = nil error, want error", c.args)
			}
			continue
		}
		if err != nil || dir != c.dir || port != c.port {
			t.Errorf("parseRootPort(%q) = %q, %d, %v; want %q, %d, nil", c.args, dir, port, err, c.dir, c.port)
		}
	}
}

func TestParseRoot(t *testing.T) {
	cases := []struct {
		args []string
		dir  string
		bad  bool
	}{
		{[]string{}, ".", false},
		{[]string{"./x"}, "./x", false},
		{[]string{"./x", "y"}, "", true},
		{[]string{"--port", "9000"}, "", true},
	}
	for _, c := range cases {
		dir, err := parseRoot(c.args)
		if c.bad {
			if err == nil {
				t.Errorf("parseRoot(%q) = nil error, want error", c.args)
			}
			continue
		}
		if err != nil || dir != c.dir {
			t.Errorf("parseRoot(%q) = %q, %v; want %q, nil", c.args, dir, err, c.dir)
		}
	}
}

func TestMainUsageAndUnknownCommand(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := Main(nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "usage: mino") {
		t.Fatalf("Main(nil) = %d, stdout %q; want 0 and usage", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := Main([]string{"bogus"}, &out, &errBuf); code != 2 || !strings.Contains(errBuf.String(), `unknown command "bogus"`) {
		t.Fatalf("Main(bogus) = %d, stderr %q; want 2", code, errBuf.String())
	}
}

func TestResolveRootResolvesSymlink(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	got, err := resolveRoot(link)
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(root); got != want {
		t.Fatalf("resolveRoot(link) = %q, want %q", got, want)
	}
}

func TestSubcommandHelp(t *testing.T) {
	cases := [][]string{
		{"serve", "-h"}, {"serve", "--help"},
		{"start", "--help"}, {"stop", "--help"}, {"status", "-h"},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		if code := Main(args, &out, &errBuf); code != 0 {
			t.Errorf("Main(%q) = %d, stderr %q; want 0", args, code, errBuf.String())
			continue
		}
		if !strings.Contains(out.String(), "usage: mino") {
			t.Errorf("Main(%q) stdout = %q; want the usage text", args, out.String())
		}
		for _, name := range []string{"serve", "start", "stop", "status", "help"} {
			if !strings.Contains(out.String(), name) {
				t.Errorf("Main(%q) usage does not list %q", args, name)
			}
		}
	}
}

func TestAcquireSettledWaitsOutAProbe(t *testing.T) {
	root := t.TempDir()
	held, err := runstate.Acquire(root)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(15 * time.Millisecond)
		_ = held.Release()
	}()
	l, err := acquireSettled(root)
	if err != nil {
		t.Fatalf("acquireSettled: %v", err)
	}
	_ = l.Release()
}

func TestBadDirectoryIsARuntimeError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	var out, errBuf bytes.Buffer
	if code := Main([]string{"serve", missing}, &out, &errBuf); code != 1 {
		t.Fatalf("Main(serve missing) = %d, want 1", code)
	}
	if !strings.Contains(errBuf.String(), "existing directory") {
		t.Fatalf("stderr = %q, want the directory error", errBuf.String())
	}
	if strings.Contains(errBuf.String(), "usage:") {
		t.Fatalf("stderr = %q, want no usage dump for a bad directory", errBuf.String())
	}
}
