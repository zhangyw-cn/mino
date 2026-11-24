package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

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
