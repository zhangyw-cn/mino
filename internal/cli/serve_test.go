package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

func TestServeLifecycle(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var out, errBuf bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- serve(ctx, target{dir: root, root: root, port: 0}, &out, &errBuf) }()

	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })
	resp, err := http.Get(st.URL + "api/meta")
	if err != nil {
		t.Fatalf("GET %sapi/meta: %v", st.URL, err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET api/meta = %d, want 200", resp.StatusCode)
	}
	if st.Port == 0 || !strings.Contains(st.URL, ":"+strconv.Itoa(st.Port)) {
		t.Fatalf("state = %+v, want the real listening port", st)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
	if _, err := runstate.ReadState(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("state after shutdown = %v, want removed", err)
	}
	if !strings.Contains(out.String(), st.URL) {
		t.Fatalf("stdout = %q, want the URL %q", out.String(), st.URL)
	}
	l, err := runstate.Acquire(root)
	if err != nil {
		t.Fatalf("lock after shutdown: %v", err)
	}
	l.Release()
}

// A cancelled context must end serve before it starts listening: Ctrl+C during
// a slow workspace scan should not look ignored.
func TestServeEnablesFulltextFromConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".mino"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "name = \"demo\"\nport = 0\nhost = \"127.0.0.1\"\nfulltext_index = true\n"
	if err := os.WriteFile(filepath.Join(root, ".mino", "config.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("<p>unique-needle</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errBuf bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- serve(ctx, target{dir: root, root: root, port: 0}, &out, &errBuf) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	st := waitState(t, root, func(s runstate.State) bool { return s.URL != "" })
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get(st.URL + "api/fulltext?q=unique-needle")
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Enabled bool `json:"enabled"`
			Results []struct {
				Path string `json:"path"`
			} `json:"results"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			resp.Body.Close()
			t.Fatal(err)
		}
		resp.Body.Close()
		if body.Enabled {
			for _, item := range body.Results {
				if item.Path == "a.html" {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("fulltext never indexed a.html; last enabled=%v results=%v", body.Enabled, body.Results)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestServeStopsBeforeListeningWhenCancelled(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errBuf bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- serve(ctx, target{dir: root, root: root, port: 0}, &out, &errBuf) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serve ignored a cancelled context")
	}
	if strings.Contains(out.String(), "http://") {
		t.Fatalf("stdout = %q, want no URL after cancellation", out.String())
	}
	if _, err := runstate.ReadState(root); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("state after cancellation = %v, want removed", err)
	}
}
