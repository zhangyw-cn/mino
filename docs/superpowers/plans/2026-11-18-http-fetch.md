# HTTP Fetch Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a workspace HTML page ask Mino to perform one buffered text HTTP call and receive the upstream status, headers, and body.

**Architecture:** `internal/httpcall` parses one JSON request and performs one outbound call. `internal/server` exposes that as `POST /api/dev/http/fetch` and serves `GET /api/dev/resource/sdk/http.js`. The browser script sets `Mino.http` and posts the caller's object unchanged. There is no settings route and no config file.

**Tech Stack:** Go 1.24, net/http, TypeScript, Vitest, Vite 6.

**Spec:** `docs/superpowers/specs/2026-11-18-http-fetch-design.md` (approved 2026-11-18).

## Global Constraints

- Routes added by this work: `POST /api/dev/http/fetch` and `GET /api/dev/resource/sdk/http.js`. No `GET` or `PUT /api/dev/http/settings`.
- Do not move or change `/api/config`, `/api/tree`, `/api/search`, `/api/meta`, `/api/events`, `/api/raw/`, `/api/html/`, or `/api/dev/llm/`.
- The JSON object accepts only `method`, `url`, `headers`, and `body`. Unknown fields, wrong types, illegal JSON, a non-object root, and a raw body over 1 MiB (1048576 bytes) are 400 `请求无效`.
- Check order after the shape is valid: method, then URL, then headers, then a non-empty body on `GET` or `HEAD`. Return the first failure.
- `method`, after trim, is exactly `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, or `DELETE`. Anything else is 400 `方法无效`.
- `url`, after trim, is an absolute `http` or `https` URL with a non-empty host, no userinfo (an empty username still counts), and no fragment. Otherwise 400 `地址无效`. Loopback, LAN, and IPv6 hosts are allowed.
- Header names must be HTTP tokens (RFC 9110 `tchar`). Two JSON keys that canonicalize to the same header are 400 `请求无效`. A value containing `\r` or `\n` is 400 `请求无效`. The denied names, compared case-insensitively, are `Host`, `Content-Length`, `Transfer-Encoding`, `Connection`, `Keep-Alive`, `Upgrade`, `TE`, `Trailer`, and `Proxy-Connection`.
- `Authorization` and `Cookie` are allowed. Mino does not copy browser cookies and does not add `Content-Type`, `Forwarded`, `X-Forwarded-For`, or `Via`.
- An omitted `body` and `""` both mean no body. `GET` or `HEAD` with any other body is 400 `请求无效`.
- A completed upstream response, including 3xx, 4xx, and 5xx, is HTTP 200 and `{"status":<code>,"headers":{...},"body":"..."}`. `headers` is `{}` when empty, never `null`. Header names are canonical. Repeated values, including `Set-Cookie`, join with `", "` in receive order. Omit `Connection`, `Keep-Alive`, `Proxy-Connection`, `Transfer-Encoding`, `TE`, `Trailer`, `Upgrade`, `Content-Length`, and `Content-Encoding`. Do not read trailers. Do not follow redirects. 1xx stays inside `net/http`.
- The transport may decompress. The returned body is the decompressed text. A caller-supplied `Accept-Encoding` disables that decompression; the bytes must still be valid UTF-8.
- Decompressed body over 1 MiB is 502 `响应超过上限`, with none of that body returned. Invalid UTF-8, or a parsed `charset` other than `utf-8`, is 502 `响应不是文本`. An absent or unparseable `Content-Type` only requires valid UTF-8. An empty body is valid text.
- Connection, DNS, or TLS failure before response headers is 502 `上游请求失败`. The client `Timeout` and the 30-second context deadline are both 502 `上游超时`. Caller cancel writes no response and is not a timeout.
- Logs use `url.Host` only. They include method, host, upstream status or Mino status plus `error`, and duration. A cancel logs `upstream=0`. Path, query, request headers, response headers, and bodies stay out of the log.
- `Mino.http(request, options)` posts `request` unchanged to `/api/dev/http/fetch`. It installs onto an existing non-null non-array `Mino` object, otherwise assigns `{ http }`. Abort rejects with `已取消`. A non-object `options`, or a `signal` that is not an `AbortSignal`, rejects with `请求无效` and does not fetch. A non-200 JSON `error` string rejects with that string. A bad success shape or a non-200 body without that string rejects with `请求失败`.
- The script route returns the embedded file with `Content-Type: text/javascript; charset=utf-8` and `Cache-Control: no-cache`. A missing embed is 500 `embedded UI unavailable`.
- No settings category and no `docs/config.md` key. `docs/dev-api.md` changes from four paths to six.
- Each commit adds only the paths listed in that task, plus dist files rewritten by that task's `npm run build`.

## File structure

- `internal/httpcall/parse.go` — strict JSON parsing and URL/header checks. No network.
- `internal/httpcall/call.go` — one outbound call, text checks, and response header filtering.
- `internal/httpcall/client.go` — the 30-second client that does not follow redirects.
- `internal/server/dev_http.go` — `POST /api/dev/http/fetch` and `GET /api/dev/resource/sdk/http.js`.
- `internal/server/server.go` — construct the client and register the two routes. No other behavior changes.
- `web/src/http/http-client.ts` — `http(request, options?)`.
- `web/src/http/http-global.ts` — assigns `globalThis.Mino.http`. Vite emits `internal/ui/dist/sdk/http.js`.
- `docs/dev-api.md`, `docs/http.md`, `README.md`, `example/playground/http.html`.

---

### Task 1: Parse the fetch body

**Files:**
- Create: `internal/httpcall/parse.go`
- Test: `internal/httpcall/parse_test.go`

**Interfaces:**
- Consumes: nothing
- Produces:
  - `type Error struct { Status int; Message string }` with `func (e *Error) Error() string`
  - `type Request struct { Method, URL, Body string; Headers map[string]string }`
  - `func Parse(raw []byte) (Request, *Error)`
  - On a semantic error (`方法无效`, `地址无效`, a bad header, or a `GET`/`HEAD` body), `Request` still carries the method and URL strings that were read. On a shape error it is the zero `Request`.

- [ ] **Step 1: Write the failing test**

Create `internal/httpcall/parse_test.go`:

```go
package httpcall

import (
	"bytes"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	ok, apiErr := Parse([]byte(`{"method":" GET ","url":" https://example.com/a ","headers":{"content-type":"application/json","Authorization":"Bearer t"},"body":"{}"}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if ok.Method != "GET" || ok.URL != "https://example.com/a" || ok.Body != "{}" {
		t.Fatalf("request %+v", ok)
	}
	if ok.Headers["Content-Type"] != "application/json" || ok.Headers["Authorization"] != "Bearer t" {
		t.Fatalf("headers %#v", ok.Headers)
	}

	got, apiErr := Parse([]byte(`{"method":"POST","url":"http://[::1]:8080/x"}`))
	if apiErr != nil || got.Headers != nil || got.Body != "" {
		t.Fatalf("ipv6 %+v err %v", got, apiErr)
	}

	cases := []struct {
		body    string
		message string
	}{
		{`{"method":"GET","url":"https://example.com","extra":1}`, "请求无效"},
		{`null`, "请求无效"},
		{`[]`, "请求无效"},
		{`{"method":"GET","url":"https://example.com"}{}`, "请求无效"},
		{`{"url":"https://example.com"}`, "请求无效"},
		{`{"method":1,"url":"https://example.com"}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":[]}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"":"a"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"Bad Name":"a"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"X-A":"a\nb"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"Host":"evil"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"te":"trailers"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","headers":{"Content-Type":"a","content-type":"b"}}`, "请求无效"},
		{`{"method":"GET","url":"https://example.com","body":"x"}`, "请求无效"},
		{`{"method":"HEAD","url":"https://example.com","body":"x"}`, "请求无效"},
		{`{"method":"get","url":"not a url"}`, "方法无效"},
		{`{"method":" ","url":"https://example.com"}`, "方法无效"},
		{`{"method":"POST","url":"https://user:pass@example.com/a?token=secret"}`, "地址无效"},
		{`{"method":"POST","url":"https://example.com/a#frag"}`, "地址无效"},
		{`{"method":"POST","url":"https://@example.com/"}`, "地址无效"},
		{`{"method":"POST","url":"ftp://example.com/"}`, "地址无效"},
		{`{"method":"POST","url":"example.com"}`, "地址无效"},
	}
	for _, tc := range cases {
		req, apiErr := Parse([]byte(tc.body))
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != tc.message {
			t.Fatalf("body %s got status %v message %v", tc.body, statusOf(apiErr), messageOf(apiErr))
		}
		if tc.message == "方法无效" && (req.Method != "get" && req.Method != "") {
			t.Fatalf("method retained %q for %s", req.Method, tc.body)
		}
		if strings.Contains(tc.body, "token=secret") && !strings.Contains(req.URL, "token=secret") {
			t.Fatal("semantic error dropped the url")
		}
	}

	empty, apiErr := Parse([]byte(`{"method":"GET","url":"https://example.com","body":""}`))
	if apiErr != nil || empty.Body != "" {
		t.Fatalf("empty body %+v %v", empty, apiErr)
	}

	oversized := bytes.Repeat([]byte("a"), 1<<20+1)
	if _, apiErr = Parse(oversized); apiErr == nil || apiErr.Message != "请求无效" {
		t.Fatalf("oversize %v", apiErr)
	}
}

func statusOf(err *Error) int {
	if err == nil {
		return 0
	}
	return err.Status
}

func messageOf(err *Error) string {
	if err == nil {
		return ""
	}
	return err.Message
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/httpcall/ -count=1 -run TestParse`

Expected: FAIL with `undefined: Parse`

- [ ] **Step 3: Write the parser**

Create `internal/httpcall/parse.go`:

```go
package httpcall

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

type Request struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    string
}

var deniedRequestHeaders = map[string]struct{}{
	"Host": {}, "Content-Length": {}, "Transfer-Encoding": {}, "Connection": {},
	"Keep-Alive": {}, "Upgrade": {}, "Te": {}, "Trailer": {}, "Proxy-Connection": {},
}

func Parse(raw []byte) (Request, *Error) {
	if len(raw) > 1<<20 {
		return Request{}, invalidBody()
	}
	obj, apiErr := oneJSONObject(raw)
	if apiErr != nil {
		return Request{}, apiErr
	}
	for key := range obj {
		switch key {
		case "method", "url", "headers", "body":
		default:
			return Request{}, invalidBody()
		}
	}
	methodRaw, ok := obj["method"]
	if !ok {
		return Request{}, invalidBody()
	}
	method, ok := jsonString(methodRaw)
	if !ok {
		return Request{}, invalidBody()
	}
	urlRaw, ok := obj["url"]
	if !ok {
		return Request{}, invalidBody()
	}
	rawURL, ok := jsonString(urlRaw)
	if !ok {
		return Request{}, invalidBody()
	}
	req := Request{Method: strings.TrimSpace(method), URL: strings.TrimSpace(rawURL)}
	switch req.Method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE":
	default:
		return req, &Error{Status: http.StatusBadRequest, Message: "方法无效"}
	}
	if apiErr = validateURL(req.URL); apiErr != nil {
		return req, apiErr
	}
	if rawHeaders, ok := obj["headers"]; ok {
		headers, apiErr := parseHeaders(rawHeaders)
		if apiErr != nil {
			return req, apiErr
		}
		req.Headers = headers
	}
	if rawBody, ok := obj["body"]; ok {
		body, ok := jsonString(rawBody)
		if !ok {
			return req, invalidBody()
		}
		req.Body = body
	}
	if (req.Method == "GET" || req.Method == "HEAD") && req.Body != "" {
		return req, invalidBody()
	}
	return req, nil
}

func validateURL(raw string) *Error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.Fragment != "" {
		return &Error{Status: http.StatusBadRequest, Message: "地址无效"}
	}
	return nil
}

func parseHeaders(raw json.RawMessage) (map[string]string, *Error) {
	fields, ok := jsonObject(raw)
	if !ok {
		return nil, invalidBody()
	}
	out := make(map[string]string, len(fields))
	for name, rawValue := range fields {
		value, ok := jsonString(rawValue)
		if !ok || !validToken(name) || strings.ContainsAny(value, "\r\n") {
			return nil, invalidBody()
		}
		canon := http.CanonicalHeaderKey(name)
		if _, exists := out[canon]; exists {
			return nil, invalidBody()
		}
		if _, denied := deniedRequestHeaders[canon]; denied {
			return nil, invalidBody()
		}
		out[canon] = value
	}
	return out, nil
}

const headerToken = "!#$%&'*+-.^_`|~0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func validToken(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !strings.ContainsRune(headerToken, rune(name[i])) {
			return false
		}
	}
	return true
}

func oneJSONObject(raw []byte) (map[string]json.RawMessage, *Error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var obj map[string]json.RawMessage
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil, invalidBody()
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, invalidBody()
	}
	return obj, nil
}

func jsonObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

func jsonString(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}

func invalidBody() *Error {
	return &Error{Status: http.StatusBadRequest, Message: "请求无效"}
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `gofmt -w internal/httpcall/parse.go internal/httpcall/parse_test.go && go test ./internal/httpcall/ -count=1 -run TestParse`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/httpcall/parse.go internal/httpcall/parse_test.go
git commit -m "$(cat <<'EOF'
feat: parse dev HTTP fetch requests

EOF
)"
```

---

### Task 2: Perform one outbound call

**Files:**
- Create: `internal/httpcall/call.go`
- Create: `internal/httpcall/client.go`
- Test: `internal/httpcall/call_test.go`

**Interfaces:**
- Consumes: `Request` and `Error` from Task 1
- Produces:
  - `type Result struct { Status int \`json:"status"\`; Headers map[string]string \`json:"headers"\`; Body string \`json:"body"\` }`
  - `func Do(ctx context.Context, client *http.Client, req Request) (Result, *Error)`
  - `func UpstreamClient() *http.Client`
  - Cancel before a completed body returns a zero `Result` and a nil `*Error`. `Headers` on success is an empty map, never nil.

- [ ] **Step 1: Write the failing test**

Create `internal/httpcall/call_test.go`:

```go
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
	if !ok || transport.ResponseHeaderTimeout != 30*time.Second {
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
```

The `/gzip` case in `TestDoTextLimits` sends `Accept-Encoding` itself, so the bytes stay compressed and fail the UTF-8 check. `TestDoGzipAndFailure` leaves encoding to the transport and expects decompressed text. 1xx responses are not handled in this package; `net/http` consumes them before `Do` sees a final response.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/httpcall/ -count=1 -run 'TestDo'`

Expected: FAIL with `undefined: Do`

- [ ] **Step 3: Write the call and the client**

Create `internal/httpcall/client.go`:

```go
package httpcall

import (
	"net/http"
	"time"
)

func UpstreamClient() *http.Client {
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
```

Create `internal/httpcall/call.go`:

```go
package httpcall

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

type Result struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

var droppedResponseHeaders = map[string]struct{}{
	"Connection": {}, "Keep-Alive": {}, "Proxy-Connection": {}, "Transfer-Encoding": {},
	"Te": {}, "Trailer": {}, "Upgrade": {}, "Content-Length": {}, "Content-Encoding": {},
}

func Do(ctx context.Context, client *http.Client, req Request) (Result, *Error) {
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return Result{}, &Error{Status: http.StatusBadRequest, Message: "地址无效"}
	}
	for name, value := range req.Headers {
		httpReq.Header.Set(name, value)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return Result{}, callFailure(ctx, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return Result{}, callFailure(ctx, err)
	}
	if len(raw) > 1<<20 {
		return Result{}, &Error{Status: http.StatusBadGateway, Message: "响应超过上限"}
	}
	if apiErr := checkText(resp.Header.Get("Content-Type"), raw); apiErr != nil {
		return Result{}, apiErr
	}
	return Result{Status: resp.StatusCode, Headers: responseHeaders(resp.Header), Body: string(raw)}, nil
}

func callFailure(ctx context.Context, err error) *Error {
	if isTimeout(err) || isTimeout(ctx.Err()) {
		return &Error{Status: http.StatusBadGateway, Message: "上游超时"}
	}
	if ctx.Err() != nil {
		return nil
	}
	return &Error{Status: http.StatusBadGateway, Message: "上游请求失败"}
}

func isTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func checkText(contentType string, raw []byte) *Error {
	if contentType != "" {
		_, params, err := mime.ParseMediaType(contentType)
		if err == nil {
			if charset, ok := params["charset"]; ok {
				charset = strings.Trim(strings.TrimSpace(charset), `"`)
				if !strings.EqualFold(charset, "utf-8") {
					return &Error{Status: http.StatusBadGateway, Message: "响应不是文本"}
				}
			}
		}
	}
	if !utf8.Valid(raw) {
		return &Error{Status: http.StatusBadGateway, Message: "响应不是文本"}
	}
	return nil
}

func responseHeaders(header http.Header) map[string]string {
	out := map[string]string{}
	for name, values := range header {
		if _, drop := droppedResponseHeaders[name]; drop {
			continue
		}
		out[name] = strings.Join(values, ", ")
	}
	return out
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `gofmt -w internal/httpcall/call.go internal/httpcall/client.go internal/httpcall/call_test.go && go test ./internal/httpcall/ -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/httpcall/call.go internal/httpcall/client.go internal/httpcall/call_test.go
git commit -m "$(cat <<'EOF'
feat: perform one outbound HTTP call

EOF
)"
```

---

### Task 3: Serve POST /api/dev/http/fetch

**Files:**
- Create: `internal/server/dev_http.go`
- Modify: `internal/server/server.go` (`Server` struct, `New`, and `Handler`)
- Test: `internal/server/dev_http_test.go`

**Interfaces:**
- Consumes: `httpcall.Parse`, `httpcall.Do`, `httpcall.UpstreamClient`, `httpcall.Request`, `httpcall.Result`, `httpcall.Error`
- Produces: `POST /api/dev/http/fetch` on the existing server handler. `New` stores one `UpstreamClient` on `Server.httpClient`.

- [ ] **Step 1: Write the failing test**

Create `internal/server/dev_http_test.go`:

```go
package server_test

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDevHTTPFetch(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	_, ts, _ := newTestServer(t)
	defer ts.Close()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" || strings.Contains(r.URL.Path, "secret") {
			body, _ := io.ReadAll(r.Body)
			if r.Header.Get("Authorization") != "Bearer super-secret-key" || string(body) != "super-secret-body" {
				t.Errorf("forwarded request path %s auth %q body %q", r.URL.Path, r.Header.Get("Authorization"), body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	payload := `{"method":"POST","url":"` + upstream.URL + `/secret-path?token=super-secret-query","headers":{"Authorization":"Bearer super-secret-key"},"body":"super-secret-body"}`
	res, body := devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", payload)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"status":201`) || !strings.Contains(body, `"body":"{\"ok\":true}"`) {
		t.Fatalf("fetch status %d body %s", res.StatusCode, body)
	}
	logged := logs.String()
	if !strings.Contains(logged, "method=POST") || !strings.Contains(logged, "upstream=201") || !strings.Contains(logged, "duration=") {
		t.Fatalf("log %q", logged)
	}
	for _, secret := range []string{"super-secret-query", "super-secret-key", "super-secret-body", "secret-path", `{"ok":true}`} {
		if strings.Contains(logged, secret) {
			t.Fatalf("log leaked %s in %q", secret, logged)
		}
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", `{"method":"GET","url":"https://user:pass@example.com/a?token=super-secret-query"}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "地址无效") {
		t.Fatalf("userinfo status %d body %s", res.StatusCode, body)
	}
	if strings.Contains(logs.String(), "super-secret-query") || strings.Contains(logs.String(), "user:pass") {
		t.Fatalf("invalid url log %q", logs.String())
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", `{"method":"get","url":"https://example.com"}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "方法无效") {
		t.Fatalf("method status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", strings.Repeat("x", 1<<20+1))
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "请求无效") {
		t.Fatalf("oversize status %d body %s", res.StatusCode, body)
	}

	hit := make(chan struct{})
	canceled := make(chan struct{})
	holding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(hit)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-time.After(3 * time.Second):
		}
	}))
	defer holding.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/dev/http/fetch", strings.NewReader(`{"method":"GET","url":"`+holding.URL+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	done := make(chan *http.Response, 1)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Errorf("client: %v", err)
		}
		done <- res
	}()
	select {
	case <-hit:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("upstream not called")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream request was not canceled")
	}
	select {
	case res := <-done:
		if res == nil {
			t.Fatal("client returned no response")
		}
		data, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if strings.Contains(string(data), "error") || strings.Contains(string(data), "上游超时") {
			t.Fatalf("cancel wrote %s", data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled request did not return")
	}
	if !strings.Contains(logs.String(), "upstream=0") || !strings.Contains(logs.String(), "host=") {
		t.Fatalf("cancel log %q", logs.String())
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/server/ -count=1 -run TestDevHTTPFetch`

Expected: FAIL with 404, because the route is not registered

- [ ] **Step 3: Add the route and handler**

In `internal/server/server.go`, add `"github.com/zhangyw-cn/mino/internal/httpcall"` to the import block. Add `httpClient *http.Client` to `Server`. Inside `New`, set `httpClient: httpcall.UpstreamClient()` on the struct literal. Inside `Handler`, after the llm routes, add:

```go
mux.HandleFunc("POST /api/dev/http/fetch", s.postHTTPFetch)
```

Create `internal/server/dev_http.go`:

```go
package server

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/zhangyw-cn/mino/internal/httpcall"
)

func (s *Server) postHTTPFetch(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		apiErr := &httpcall.Error{Status: http.StatusBadRequest, Message: "请求无效"}
		logHTTPFetch(httpcall.Request{}, apiErr, 0, time.Since(started))
		writeHTTPCallError(w, apiErr)
		return
	}
	req, apiErr := httpcall.Parse(raw)
	if apiErr != nil {
		logHTTPFetch(req, apiErr, 0, time.Since(started))
		writeHTTPCallError(w, apiErr)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, apiErr := httpcall.Do(ctx, s.httpClient, req)
	if apiErr == nil && result.Status == 0 {
		logHTTPFetch(req, nil, 0, time.Since(started))
		return
	}
	if apiErr != nil {
		logHTTPFetch(req, apiErr, 0, time.Since(started))
		writeHTTPCallError(w, apiErr)
		return
	}
	logHTTPFetch(req, nil, result.Status, time.Since(started))
	writeJSON(w, result)
}

func logHTTPFetch(req httpcall.Request, apiErr *httpcall.Error, upstream int, elapsed time.Duration) {
	host := httpCallHost(req.URL)
	if apiErr != nil {
		log.Printf("http fetch method=%s host=%s status=%d error=%s duration=%s", req.Method, host, apiErr.Status, apiErr.Message, elapsed)
		return
	}
	log.Printf("http fetch method=%s host=%s upstream=%d duration=%s", req.Method, host, upstream, elapsed)
}

func httpCallHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func writeHTTPCallError(w http.ResponseWriter, apiErr *httpcall.Error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: apiErr.Message})
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `gofmt -w internal/server/dev_http.go internal/server/server.go internal/server/dev_http_test.go && go test ./internal/server/ -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/server/dev_http.go internal/server/server.go internal/server/dev_http_test.go
git commit -m "$(cat <<'EOF'
feat: serve POST /api/dev/http/fetch

EOF
)"
```

---

### Task 4: Add Mino.http

**Files:**
- Create: `web/src/http/http-client.ts`
- Create: `web/src/http/http-global.ts`
- Test: `web/src/http/http-client.test.ts`

**Interfaces:**
- Consumes: the JSON contract from Task 3. The script does not import Go.
- Produces:
  - `export async function http(request: unknown, options?: { signal?: AbortSignal }, fetchImpl?: typeof fetch): Promise<{ status: number; headers: Record<string, string>; body: string }>`
  - `export function installHttp(target: { Mino?: unknown }): void`
  - `installHttp(globalThis)` runs from `http-global.ts`

- [ ] **Step 1: Write the failing test**

Create `web/src/http/http-client.test.ts`:

```ts
import { describe, expect, it, vi } from "vitest";
import { http } from "./http-client";
import { installHttp } from "./http-global";

const request = {
  method: "POST",
  url: "https://example.com/v1/items",
  headers: { "Content-Type": "application/json" },
  body: "{\"name\":\"a\"}",
};

function recordedFetch(response: Response) {
  const calls: { url: string; method: string; body: string }[] = [];
  const fetchImpl: typeof fetch = async (input, init) => {
    calls.push({
      url: String(input),
      method: init?.method ?? "GET",
      body: typeof init?.body === "string" ? init.body : "",
    });
    return response;
  };
  return { calls, fetchImpl };
}

describe("installHttp", () => {
  it("keeps existing fields and sets http", () => {
    const mino = { chat: () => undefined };
    const target: { Mino: { chat: () => undefined; http?: typeof http } } = { Mino: mino };
    installHttp(target);
    expect(target.Mino).toBe(mino);
    expect(target.Mino.chat).toBe(mino.chat);
    expect(target.Mino.http).toBe(http);
  });

  it("replaces a null Mino with an object that has http", () => {
    const target: { Mino: { http: typeof http } | null } = { Mino: null };
    installHttp(target);
    expect(target.Mino).toEqual({ http });
  });
});

describe("http", () => {
  it("posts the request object unchanged", async () => {
    const { calls, fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ status: 201, headers: { "Content-Type": "application/json" }, body: "{\"id\":1}", extra: true }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    const result = await http(request, undefined, fetchImpl);
    expect(result).toEqual({ status: 201, headers: { "Content-Type": "application/json" }, body: "{\"id\":1}" });
    expect(calls[0]).toEqual({
      url: "/api/dev/http/fetch",
      method: "POST",
      body: JSON.stringify(request),
    });
  });

  it("rejects with the JSON error string", async () => {
    const { fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ error: "地址无效" }), {
        status: 400,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(http(request, undefined, fetchImpl)).rejects.toThrow("地址无效");
  });

  it("rejects with 请求失败 when the success shape is wrong", async () => {
    const { fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ status: 200, headers: [], body: "" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(http(request, undefined, fetchImpl)).rejects.toThrow("请求失败");
  });

  it("rejects with 请求失败 when a non-200 body has no error string", async () => {
    const { fetchImpl } = recordedFetch(new Response("nope", { status: 502 }));
    await expect(http(request, undefined, fetchImpl)).rejects.toThrow("请求失败");
  });

  it("rejects with 已取消 and does not fetch when the signal is already aborted", async () => {
    const fetchImpl = vi.fn<typeof fetch>();
    await expect(http(request, { signal: AbortSignal.abort() }, fetchImpl)).rejects.toThrow("已取消");
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("rejects with 请求无效 and does not fetch when options is an array", async () => {
    const fetchImpl = vi.fn<typeof fetch>();
    await expect(http(request, [] as unknown as { signal?: AbortSignal }, fetchImpl)).rejects.toThrow("请求无效");
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("rejects with 已取消 when the signal aborts during fetch", async () => {
    const controller = new AbortController();
    let markStarted: () => void = () => {};
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    const fetchImpl: typeof fetch = (_input, init) => {
      markStarted();
      return new Promise((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => {
          reject(new DOMException("The operation was aborted.", "AbortError"));
        });
      });
    };
    const pending = http(request, { signal: controller.signal }, fetchImpl);
    await started;
    controller.abort();
    await expect(pending).rejects.toThrow("已取消");
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/http/http-client.test.ts`

Expected: FAIL because `./http-client` cannot be resolved

- [ ] **Step 3: Write the client and the installer**

Create `web/src/http/http-client.ts`:

```ts
export type HTTPResult = {
  status: number;
  headers: Record<string, string>;
  body: string;
};

type HTTPOptions = {
  signal?: AbortSignal;
};

export async function http(
  request: unknown,
  options?: HTTPOptions,
  fetchImpl?: typeof fetch,
): Promise<HTTPResult> {
  const signal = readSignal(options);
  if (signal?.aborted) {
    throw new Error("已取消");
  }

  const controller = new AbortController();
  const abortFromCaller = () => controller.abort();
  signal?.addEventListener("abort", abortFromCaller);

  try {
    const doFetch = fetchImpl ?? fetch;
    const response = await doFetch("/api/dev/http/fetch", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
      signal: controller.signal,
    });
    if (response.status !== 200) throw await jsonError(response);
    return await readResult(response);
  } catch (err) {
    if (signal?.aborted) throw new Error("已取消");
    throw err;
  } finally {
    signal?.removeEventListener("abort", abortFromCaller);
  }
}

function readSignal(options: HTTPOptions | undefined): AbortSignal | undefined {
  if (options === undefined) return undefined;
  if (options === null || typeof options !== "object" || Array.isArray(options)) {
    throw new Error("请求无效");
  }
  if (options.signal === undefined) return undefined;
  if (!(options.signal instanceof AbortSignal)) throw new Error("请求无效");
  return options.signal;
}

async function readResult(response: Response): Promise<HTTPResult> {
  let payload: unknown;
  try {
    payload = await response.json();
  } catch {
    throw new Error("请求失败");
  }
  if (!isRecord(payload) || typeof payload.status !== "number" || typeof payload.body !== "string") {
    throw new Error("请求失败");
  }
  if (!isStringRecord(payload.headers)) throw new Error("请求失败");
  return { status: payload.status, headers: payload.headers, body: payload.body };
}

async function jsonError(response: Response): Promise<Error> {
  try {
    const payload: unknown = await response.json();
    if (isRecord(payload) && typeof payload.error === "string") return new Error(payload.error);
  } catch {
    return new Error("请求失败");
  }
  return new Error("请求失败");
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function isStringRecord(value: unknown): value is Record<string, string> {
  if (!isRecord(value)) return false;
  return Object.values(value).every((item) => typeof item === "string");
}
```

Create `web/src/http/http-global.ts`:

```ts
import { http } from "./http-client";

declare global {
  var Mino: unknown;
}

export function installHttp(target: { Mino?: unknown }): void {
  const current = target.Mino;
  if (current !== null && typeof current === "object" && !Array.isArray(current)) {
    (current as { http: typeof http }).http = http;
    return;
  }
  target.Mino = { http };
}

installHttp(globalThis);
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npx vitest run src/http/http-client.test.ts`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/http/http-client.ts web/src/http/http-global.ts web/src/http/http-client.test.ts
git commit -m "$(cat <<'EOF'
feat: add Mino.http for workspace pages

EOF
)"
```

---

### Task 5: Serve the HTTP script

**Files:**
- Modify: `web/vite.config.ts` (add the `httpSdk` input and filename)
- Modify: `internal/server/server.go` (register the GET route)
- Modify: `internal/server/dev_http.go` (add `httpSDK`)
- Test: `internal/server/dev_http_test.go` (add `TestDevHTTPSDK`)
- Build output: `internal/ui/dist/sdk/http.js` and any other files `npm run build` rewrites

**Interfaces:**
- Consumes: `web/src/http/http-global.ts` from Task 4, and `ui.FS`
- Produces: `GET /api/dev/resource/sdk/http.js` returning `dist/sdk/http.js`

- [ ] **Step 1: Write the failing test**

Append to `internal/server/dev_http_test.go`:

```go
func TestDevHTTPSDK(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/dev/resource/sdk/http.js")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if res.Header.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("type %q", res.Header.Get("Content-Type"))
	}
	if res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache %q", res.Header.Get("Cache-Control"))
	}
	want, err := ui.FS.ReadFile("dist/sdk/http.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, want) {
		t.Fatalf("sdk len %d want %d", len(body), len(want))
	}
}
```

In the import block of `internal/server/dev_http_test.go`, add `"github.com/zhangyw-cn/mino/internal/ui"` next to the other imports. The file from Task 3 does not import it yet.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/server/ -count=1 -run TestDevHTTPSDK`

Expected: FAIL with 404, or with `dist/sdk/http.js` missing from the embed

- [ ] **Step 3: Build the script and serve it**

In `web/vite.config.ts`, add `httpSdk: path.resolve(__dirname, "src/http/http-global.ts")` next to `llmSdk` in `rollupOptions.input`. In `entryFileNames`, before the hashed return, add:

```ts
if (chunkInfo.name === "httpSdk") return "sdk/http.js";
```

In `internal/server/server.go` `Handler`, next to the POST route, add:

```go
mux.HandleFunc("GET /api/dev/resource/sdk/http.js", s.httpSDK)
```

Append to `internal/server/dev_http.go`:

```go
func (s *Server) httpSDK(w http.ResponseWriter, _ *http.Request) {
	data, err := ui.FS.ReadFile("dist/sdk/http.js")
	if err != nil {
		http.Error(w, "embedded UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
```

`dev_http.go` needs the import `"github.com/zhangyw-cn/mino/internal/ui"`.

Run: `cd web && npm run build`

Expected: exit 0, and `internal/ui/dist/sdk/http.js` exists. `emptyOutDir` rewrites the rest of `internal/ui/dist`; keep those rewritten files with this task.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `gofmt -w internal/server/dev_http.go internal/server/server.go internal/server/dev_http_test.go && go test ./internal/server/ -count=1 -run 'TestDevHTTP'`

Expected: PASS. `TestDevHTTPSDK` compares the response bytes with `ui.FS`.

- [ ] **Step 5: Commit**

```bash
git add web/vite.config.ts internal/server/dev_http.go internal/server/server.go internal/server/dev_http_test.go internal/ui/dist
git commit -m "$(cat <<'EOF'
feat: serve the HTTP SDK script

EOF
)"
```

---

### Task 6: Document the call and add the example

**Files:**
- Modify: `docs/dev-api.md`
- Create: `docs/http.md`
- Modify: `README.md` (the Security section)
- Create: `example/playground/http.html`
- Test: `internal/httpcall/docs_test.go`

**Interfaces:**
- Consumes: the two routes and `Mino.http(request, options)` from Tasks 3 through 5
- Produces: the docs and example listed above. No settings copy.

- [ ] **Step 1: Write the failing test**

Create `internal/httpcall/docs_test.go`:

```go
package httpcall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPDocs(t *testing.T) {
	root := repoRoot(t)
	devAPI := readRepoFile(t, root, "docs/dev-api.md")
	for _, path := range []string{
		"POST /api/dev/http/fetch",
		"GET /api/dev/resource/sdk/http.js",
		"已经存在的路径只有这六条",
	} {
		if !strings.Contains(devAPI, path) {
			t.Errorf("docs/dev-api.md missing %s", path)
		}
	}
	if strings.Contains(devAPI, "只有这四条") {
		t.Error("docs/dev-api.md still says four paths")
	}
	httpDoc := readRepoFile(t, root, "docs/http.md")
	for _, text := range []string{
		"/api/dev/resource/sdk/http.js",
		"Mino.http(request, options)",
		"1 MiB",
		"30 秒",
		"请求无效",
		"方法无效",
		"地址无效",
		"响应超过上限",
		"响应不是文本",
		"上游请求失败",
		"上游超时",
		"不跟随重定向",
	} {
		if !strings.Contains(httpDoc, text) {
			t.Errorf("docs/http.md missing %s", text)
		}
	}
	readme := readRepoFile(t, root, "README.md")
	if !strings.Contains(readme, "docs/http.md") {
		t.Error("README.md missing docs/http.md")
	}
	example := readRepoFile(t, root, "example/playground/http.html")
	for _, text := range []string{
		"/api/dev/resource/sdk/http.js",
		"Mino.http",
		"发送",
		"error.message",
		"JSON.stringify",
	} {
		if !strings.Contains(example, text) {
			t.Errorf("example missing %s", text)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func readRepoFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/httpcall/ -count=1 -run TestHTTPDocs`

Expected: FAIL because `docs/http.md` and the example are missing

- [ ] **Step 3: Write the docs and the example**

In `docs/dev-api.md`, replace `已经存在的路径只有这四条：` with `已经存在的路径只有这六条：`. Add these rows to the table after the llm script row:

```markdown
| `POST /api/dev/http/fetch` | 工作区 HTML | 代发一次 HTTP |
| `GET /api/dev/resource/sdk/http.js` | 工作区 HTML | HTTP 短脚本 |
```

Create `docs/http.md`:

```markdown
# HTTP

工作区里的单页 HTML 可以让本机 Mino 代发一次 HTTP。没有设置页，也没有配置文件。

请求体上限 1 MiB。响应正文上限 1 MiB。整次交换上限 30 秒。不跟随重定向。

## 请求

`POST /api/dev/http/fetch` 的请求体是一个 JSON 对象，只含这四个字段：

- `method`：去掉首尾空白后只能是 `GET`、`HEAD`、`POST`、`PUT`、`PATCH`、`DELETE`。
- `url`：去掉首尾空白后必须是带主机的 `http` 或 `https` 绝对地址。可以带端口和查询串。不能带用户信息或片段。本机和局域网地址可以。
- `headers`：可以不写。写了就是字符串到字符串的对象。`Authorization` 和 `Cookie` 由页面自己提供。
- `body`：可以不写。不写或空字符串表示没有正文。`GET` 和 `HEAD` 不能带非空正文。

## 响应

上游给出响应时，包含 3xx、4xx 和 5xx，Mino 返回 200 和 `{ status, headers, body }`。`status` 是上游状态码。`headers` 没有头时是 `{}`。`body` 是收完的文本，空正文是 `""`。3xx 的 `Location` 留在 `headers` 里。

Mino 没能完成交换时返回 `{ "error": "..." }`。句子是 `请求无效`、`方法无效`、`地址无效`、`响应超过上限`、`响应不是文本`、`上游请求失败`、`上游超时`。

## 页面引用

```html
<script src="/api/dev/resource/sdk/http.js"></script>
```

```js
const result = await Mino.http(request, options)
```

`request` 原样作为 `POST /api/dev/http/fetch` 的请求体。`options` 可以不传；传入时只认 `signal`。
```

In `README.md`, at the end of the first paragraph under `## Security` (the paragraph that ends with `localStorage`), add this sentence:

```markdown
Workspace HTML can ask Mino to perform one outbound text HTTP call; see `docs/http.md`.
```

Create `example/playground/http.html`:

```html
<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>HTTP · Mino Example</title>
  <style>
    body {
      margin: 0; min-height: 100vh; display: grid; place-items: center;
      font-family: Georgia, "Times New Roman", serif; background: #0b1020; color: #e2e8f0;
    }
    main { width: min(36rem, 92vw); display: grid; gap: .75rem; }
    h1 { font-weight: 400; font-size: 1.35rem; margin: 0; }
    input, textarea {
      width: 100%; box-sizing: border-box; font: inherit; color: inherit; background: #111827;
      border: 1px solid rgb(255 255 255 / 15%); border-radius: .5rem; padding: .75rem;
    }
    textarea { min-height: 6rem; resize: vertical; }
    button {
      justify-self: start; font: inherit; color: #0b1020; background: #e2e8f0;
      border: 0; border-radius: .5rem; padding: .5rem 1rem; cursor: pointer;
    }
    button:disabled { opacity: .5; cursor: default; }
    pre {
      margin: 0; min-height: 6rem; white-space: pre-wrap;
      padding: .75rem 1rem; border-radius: .5rem; background: #111827;
      font-family: ui-monospace, Consolas, monospace; font-size: .95rem;
    }
  </style>
</head>
<body>
  <main>
    <h1>代发一次请求</h1>
    <input id="method" value="GET" />
    <input id="url" placeholder="https://example.com" />
    <textarea id="body"></textarea>
    <button type="button" id="send">发送</button>
    <pre id="output"></pre>
  </main>
  <script src="/api/dev/resource/sdk/http.js"></script>
  <script>
    const method = document.getElementById("method");
    const url = document.getElementById("url");
    const body = document.getElementById("body");
    const send = document.getElementById("send");
    const output = document.getElementById("output");
    send.addEventListener("click", async () => {
      send.disabled = true;
      output.textContent = "";
      try {
        const result = await Mino.http({ method: method.value, url: url.value, body: body.value });
        output.textContent = JSON.stringify(result, null, 2);
      } catch (error) {
        output.textContent = error.message;
      } finally {
        send.disabled = false;
      }
    });
  </script>
</body>
</html>
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `gofmt -w internal/httpcall/docs_test.go && go test ./internal/httpcall/ -count=1 -run TestHTTPDocs`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add docs/dev-api.md docs/http.md README.md example/playground/http.html internal/httpcall/docs_test.go
git commit -m "$(cat <<'EOF'
docs: describe outbound HTTP for workspace HTML

EOF
)"
```
