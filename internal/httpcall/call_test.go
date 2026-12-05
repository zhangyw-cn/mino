package httpcall

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDoSuccessAndRedirect(t *testing.T) {
	var hits int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/next" {
			_, _ = io.WriteString(w, "followed")
			return
		}
		if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" || r.Header.Get("Via") != "" {
			t.Errorf("added proxy header: %#v", r.Header)
		}
		if r.Header.Get("Content-Type") != "" {
			t.Errorf("content type %q", r.Header.Get("Content-Type"))
		}
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		w.Header().Set("Content-Length", "4")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "miss")
	}))
	defer upstream.Close()

	result, apiErr := Do(context.Background(), UpstreamClient(), Request{Method: "GET", URL: upstream.URL + "/secret-path"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Status != http.StatusNotFound || result.Body != "miss" {
		t.Fatalf("result %+v", result)
	}
	if result.Headers["Set-Cookie"] != "a=1, b=2" {
		t.Fatalf("set-cookie %q", result.Headers["Set-Cookie"])
	}
	if _, ok := result.Headers["Content-Length"]; ok {
		t.Fatal("returned content-length")
	}

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/next" {
			_, _ = io.WriteString(w, "followed")
			return
		}
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer redirect.Close()
	before := hits
	result, apiErr = Do(context.Background(), UpstreamClient(), Request{Method: "GET", URL: redirect.URL})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Status != http.StatusFound || hits != before+1 {
		t.Fatalf("redirect status %d hits %d body %q", result.Status, hits-before, result.Body)
	}
	if !bytes.Contains([]byte(result.Headers["Location"]), []byte("/next")) {
		t.Fatalf("location %#v", result.Headers)
	}
}

func TestDoTextLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("a"), 1<<20+1))
		case "/bin":
			_, _ = w.Write([]byte{0xff})
		case "/latin1":
			w.Header().Set("Content-Type", "text/plain; charset=latin1")
			_, _ = io.WriteString(w, "hi")
		case "/quoted":
			w.Header().Set("Content-Type", `text/plain; charset="UTF-8"`)
			_, _ = io.WriteString(w, "hi")
		case "/utf8alias":
			w.Header().Set("Content-Type", "text/plain; charset=utf8")
			_, _ = io.WriteString(w, "hi")
		case "/badtype":
			w.Header().Set("Content-Type", "%%%")
			_, _ = io.WriteString(w, "hi")
		case "/gzip":
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			_, _ = zw.Write([]byte("你好"))
			_ = zw.Close()
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(buf.Bytes())
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	client := UpstreamClient()

	_, apiErr := Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/big"})
	if apiErr == nil || apiErr.Status != 502 || apiErr.Message != "响应超过上限" {
		t.Fatalf("big %v", apiErr)
	}
	_, apiErr = Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/bin"})
	if apiErr == nil || apiErr.Message != "响应不是文本" {
		t.Fatalf("bin %v", apiErr)
	}
	_, apiErr = Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/latin1"})
	if apiErr == nil || apiErr.Message != "响应不是文本" {
		t.Fatalf("latin1 %v", apiErr)
	}
	_, apiErr = Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/utf8alias"})
	if apiErr == nil || apiErr.Message != "响应不是文本" {
		t.Fatalf("utf8 alias %v", apiErr)
	}
	quoted, apiErr := Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/quoted"})
	if apiErr != nil || quoted.Body != "hi" {
		t.Fatalf("quoted %+v %v", quoted, apiErr)
	}
	badType, apiErr := Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/badtype"})
	if apiErr != nil || badType.Body != "hi" {
		t.Fatalf("bad type %+v %v", badType, apiErr)
	}
	empty, apiErr := Do(context.Background(), client, Request{Method: "GET", URL: srv.URL + "/empty"})
	if apiErr != nil || empty.Status != http.StatusNoContent || empty.Body != "" || empty.Headers == nil {
		t.Fatalf("empty %+v %v", empty, apiErr)
	}
	zipped, apiErr := Do(context.Background(), client, Request{
		Method:  "GET",
		URL:     srv.URL + "/gzip",
		Headers: map[string]string{"Accept-Encoding": "gzip"},
	})
	if apiErr == nil || apiErr.Message != "响应不是文本" {
		t.Fatalf("explicit gzip %v", apiErr)
	}
	_ = zipped
}

func TestDoGzipAndFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") == "" {
			t.Errorf("transport did not request encoding")
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write([]byte("你好"))
		_ = zw.Close()
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()
	result, apiErr := Do(context.Background(), UpstreamClient(), Request{Method: "POST", URL: srv.URL, Body: "hi"})
	if apiErr != nil || result.Body != "你好" {
		t.Fatalf("gzip %+v %v", result, apiErr)
	}
	if _, ok := result.Headers["Content-Encoding"]; ok {
		t.Fatal("returned content-encoding")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	_, apiErr = Do(context.Background(), UpstreamClient(), Request{Method: "GET", URL: "http://" + addr})
	if apiErr == nil || apiErr.Status != 502 || apiErr.Message != "上游请求失败" {
		t.Fatalf("refused %v", apiErr)
	}
}

func TestDoTimeoutAndCancel(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	})}
	_, apiErr := Do(context.Background(), client, Request{Method: "GET", URL: "https://example.com"})
	if apiErr == nil || apiErr.Message != "上游超时" {
		t.Fatalf("timeout %v", apiErr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, apiErr := Do(ctx, UpstreamClient(), Request{Method: "GET", URL: "http://127.0.0.1:1"})
	if apiErr != nil || result.Status != 0 {
		t.Fatalf("cancel %+v %v", result, apiErr)
	}

	deadline, stop := context.WithTimeout(context.Background(), time.Nanosecond)
	defer stop()
	time.Sleep(time.Millisecond)
	_, apiErr = Do(deadline, UpstreamClient(), Request{Method: "GET", URL: "http://127.0.0.1:1"})
	if apiErr == nil || apiErr.Message != "上游超时" {
		t.Fatalf("deadline %v", apiErr)
	}

	got := UpstreamClient()
	if got.Timeout != 30*time.Second {
		t.Fatalf("timeout %s", got.Timeout)
	}
	transport, ok := got.Transport.(*http.Transport)
	if !ok || transport.ResponseHeaderTimeout != 30*time.Second || transport.TLSHandshakeTimeout != 30*time.Second {
		t.Fatal("header timeout")
	}
	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(got.CheckRedirect(req, nil), http.ErrUseLastResponse) {
		t.Fatal("redirect policy")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
