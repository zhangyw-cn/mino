package server

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestDevLLMNilEvents(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	t.Run("canceled", func(t *testing.T) {
		logs.Reset()
		rec := &headerRecorder{}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httpRequest(ctx)
		replyWithoutEvents(rec, req)
		if rec.code != 0 || rec.body.Len() != 0 || rec.Header().Get("Content-Type") != "" {
			t.Fatalf("code %d body %q type %q", rec.code, rec.body.Bytes(), rec.Header().Get("Content-Type"))
		}
		if logs.Len() != 0 {
			t.Fatalf("log %q", logs.String())
		}
	})

	t.Run("active", func(t *testing.T) {
		logs.Reset()
		rec := &headerRecorder{}
		replyWithoutEvents(rec, httpRequest(context.Background()))
		if rec.code != http.StatusBadGateway || !strings.Contains(rec.body.String(), `{"error":"上游请求失败"}`) {
			t.Fatalf("code %d body %q", rec.code, rec.body.Bytes())
		}
		if rec.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("type %q", rec.Header().Get("Content-Type"))
		}
		logged := logs.String()
		if !strings.Contains(logged, "status=502") || !strings.Contains(logged, "上游请求失败") {
			t.Fatalf("log %q", logged)
		}
		if strings.Contains(logged, "sk-test") || strings.Contains(logged, "duration=") {
			t.Fatalf("log leaked %q", logged)
		}
	})
}

func httpRequest(ctx context.Context) *http.Request {
	return (&http.Request{}).WithContext(ctx)
}

type headerRecorder struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (h *headerRecorder) Header() http.Header {
	if h.header == nil {
		h.header = make(http.Header)
	}
	return h.header
}

func (h *headerRecorder) WriteHeader(code int) {
	if h.code == 0 {
		h.code = code
	}
}

func (h *headerRecorder) Write(p []byte) (int, error) {
	if h.code == 0 {
		h.code = http.StatusOK
	}
	return h.body.Write(p)
}
