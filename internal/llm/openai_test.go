package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamOpenAI(t *testing.T) {
	t.Parallel()

	messages := []Message{
		{Role: "system", Content: " s "},
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "ok"},
	}

	t.Run("deltas", func(t *testing.T) {
		t.Parallel()

		gotReq := make(chan httpRequest, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
				return
			}
			gotReq <- httpRequest{
				method: r.Method,
				path:   r.URL.Path,
				auth:   r.Header.Get("Authorization"),
				kind:   r.Header.Get("Content-Type"),
				body:   body,
			}
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, ""+
				"data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n"+
				"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"because\"}}]}\n\n"+
				"data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n"+
				"data: [DONE]\n\n")
		}))
		t.Cleanup(srv.Close)

		up, apiErr := StreamOpenAI(context.Background(), srv.Client(), srv.URL+"/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if up.Status != http.StatusOK {
			t.Fatalf("status %d", up.Status)
		}
		req := <-gotReq
		if req.method != http.MethodPost {
			t.Fatalf("method %s", req.method)
		}
		if req.path != "/v1/chat/completions" {
			t.Fatalf("path %s", req.path)
		}
		if req.auth != "Bearer sk-test" {
			t.Fatalf("auth %s", req.auth)
		}
		if req.kind != "application/json" {
			t.Fatalf("content-type %s", req.kind)
		}
		assertOpenAIRequest(t, req.body, messages)

		got := collectEvents(t, up.Events)
		want := []StreamEvent{
			{Delta: "hel"},
			{Delta: "lo"},
			{Done: true},
		}
		if len(got) != len(want) {
			t.Fatalf("%+v", got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%+v", got)
			}
		}
	})

	t.Run("unauthorized", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		t.Cleanup(srv.Close)

		up, apiErr := StreamOpenAI(context.Background(), srv.Client(), srv.URL+"/v1", "sk-test", "m", messages)
		if apiErr == nil || apiErr.Status != 502 || apiErr.Message != "上游请求失败（401）" {
			t.Fatalf("%#v", apiErr)
		}
		if up.Events != nil || up.Status != 0 {
			t.Fatalf("%+v", up)
		}
	})

	t.Run("canceled", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		up, apiErr := StreamOpenAI(ctx, http.DefaultClient, "http://127.0.0.1:1/v1", "sk-test", "m", messages)
		if apiErr != nil || up.Events != nil || up.Status != 0 {
			t.Fatalf("%+v %#v", up, apiErr)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		})}
		up, apiErr := StreamOpenAI(context.Background(), client, "http://example.test/v1", "sk-test", "m", messages)
		if apiErr == nil || apiErr.Status != 502 || apiErr.Message != "上游超时" {
			t.Fatalf("%#v", apiErr)
		}
		if up.Events != nil || up.Status != 0 {
			t.Fatalf("%+v", up)
		}
	})

	t.Run("dial", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, errors.New("dial tcp: connection refused")
		})}
		up, apiErr := StreamOpenAI(context.Background(), client, "http://example.test/v1", "sk-test", "m", messages)
		if apiErr == nil || apiErr.Status != 502 || apiErr.Message != "上游请求失败" {
			t.Fatalf("%#v", apiErr)
		}
		if up.Events != nil || up.Status != 0 {
			t.Fatalf("%+v", up)
		}
	})

	t.Run("streamError", func(t *testing.T) {
		t.Parallel()

		body := "" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n" +
			"data: {\"error\":{\"message\":\"bad\"}}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n" +
			"data: [DONE]\n\n"
		up, apiErr := StreamOpenAI(context.Background(), sseClient(body), "http://example.test/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if up.Status != http.StatusOK {
			t.Fatalf("status %d", up.Status)
		}
		got := collectEvents(t, up.Events)
		want := []StreamEvent{
			{Delta: "hel"},
			{ErrMsg: "上游请求失败"},
		}
		if len(got) != len(want) {
			t.Fatalf("%+v", got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%+v", got)
			}
		}
	})

	t.Run("eof", func(t *testing.T) {
		t.Parallel()

		body := "data: {\"choices\":[{\"delta\":{\"content\":\"\"}}]}\n\n" +
			"data: {\"error\":null,\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n"
		up, apiErr := StreamOpenAI(context.Background(), sseClient(body), "http://example.test/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		got := collectEvents(t, up.Events)
		want := []StreamEvent{
			{Delta: "hel"},
			{Done: true},
		}
		if len(got) != len(want) {
			t.Fatalf("%+v", got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%+v", got)
			}
		}
	})

	t.Run("cancelStream", func(t *testing.T) {
		t.Parallel()

		pr, pw := io.Pipe()
		t.Cleanup(func() {
			_ = pw.Close()
			_ = pr.Close()
		})
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				Header:        make(http.Header),
				Body:          pr,
				ContentLength: -1,
				Request:       r,
			}, nil
		})}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		up, apiErr := StreamOpenAI(ctx, client, "http://example.test/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if _, err := io.WriteString(pw, "data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n"); err != nil {
			t.Fatal(err)
		}
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case ev, ok := <-up.Events:
			if !ok || ev != (StreamEvent{Delta: "hel"}) {
				t.Fatalf("closed=%v event=%+v", !ok, ev)
			}
		case <-timer.C:
			t.Fatal("timed out waiting for delta")
		}
		cancel()
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(2 * time.Second)
		select {
		case ev, ok := <-up.Events:
			if ok {
				t.Fatalf("after cancel %+v", ev)
			}
		case <-timer.C:
			t.Fatal("channel stayed open after cancel")
		}
	})

	t.Run("readTimeout", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				Header:        make(http.Header),
				Body:          io.NopCloser(errReader{err: &net.DNSError{Err: "i/o timeout", IsTimeout: true}}),
				ContentLength: -1,
				Request:       r,
			}, nil
		})}
		up, apiErr := StreamOpenAI(context.Background(), client, "http://example.test/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		got := collectEvents(t, up.Events)
		if len(got) != 1 || got[0] != (StreamEvent{ErrMsg: "上游超时"}) {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("readError", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				Header:        make(http.Header),
				Body:          io.NopCloser(errReader{err: errors.New("connection reset")}),
				ContentLength: -1,
				Request:       r,
			}, nil
		})}
		up, apiErr := StreamOpenAI(context.Background(), client, "http://example.test/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		got := collectEvents(t, up.Events)
		if len(got) != 1 || got[0] != (StreamEvent{ErrMsg: "上游请求失败"}) {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("deadlineDuringBody", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)

		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		up, apiErr := StreamOpenAI(ctx, srv.Client(), srv.URL+"/v1", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if up.Status != http.StatusOK {
			t.Fatalf("status %d", up.Status)
		}
		<-ctx.Done()
		// Nobody is receiving yet. A select on this already-done context drops the timeout.
		time.Sleep(100 * time.Millisecond)
		got := collectEvents(t, up.Events)
		if len(got) != 1 || got[0] != (StreamEvent{ErrMsg: "上游超时"}) {
			t.Fatalf("%+v", got)
		}
	})

	t.Run("client", func(t *testing.T) {
		t.Parallel()

		client := UpstreamClient()
		if client.Timeout != 5*time.Minute {
			t.Fatalf("timeout %s", client.Timeout)
		}
		tr, ok := client.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("transport %T", client.Transport)
		}
		if tr.ResponseHeaderTimeout != 30*time.Second {
			t.Fatalf("header timeout %s", tr.ResponseHeaderTimeout)
		}
	})
}

func TestNextSSE(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 100*1024)
	input := "event: delta\n" +
		"data: hel\n" +
		"data:\n" +
		"data: lo\n" +
		"\n" +
		": keep-alive\n" +
		"\n" +
		"data: " + long + "\n" +
		"\n"
	sc := bufio.NewScanner(strings.NewReader(input))
	event, data, ok := nextSSE(sc)
	if !ok || event != "delta" || data != "hel\n\nlo" {
		t.Fatalf("event=%q data=%q ok=%v err=%v", event, data, ok, sc.Err())
	}
	event, data, ok = nextSSE(sc)
	if !ok || event != "" || data != long {
		t.Fatalf("long event=%q len=%d ok=%v err=%v", event, len(data), ok, sc.Err())
	}
	event, data, ok = nextSSE(sc)
	if ok || event != "" || data != "" || sc.Err() != nil {
		t.Fatalf("eof event=%q data=%q ok=%v err=%v", event, data, ok, sc.Err())
	}

	over := strings.Repeat("b", 1<<20+8)
	sc = bufio.NewScanner(strings.NewReader("data: " + over + "\n\n"))
	_, _, ok = nextSSE(sc)
	if ok || !errors.Is(sc.Err(), bufio.ErrTooLong) {
		t.Fatalf("oversize ok=%v err=%v", ok, sc.Err())
	}
}

func assertOpenAIRequest(t *testing.T, raw []byte, messages []Message) {
	t.Helper()

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	for key := range obj {
		switch key {
		case "model", "stream", "messages":
		default:
			t.Fatalf("unexpected field %s", key)
		}
	}
	if len(obj) != 3 {
		t.Fatalf("fields %d", len(obj))
	}
	var got struct {
		Model    string    `json:"model"`
		Stream   bool      `json:"stream"`
		Messages []Message `json:"messages"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Model != "m" || !got.Stream {
		t.Fatalf("%+v", got)
	}
	if len(got.Messages) != len(messages) {
		t.Fatalf("%+v", got.Messages)
	}
	for i := range messages {
		if got.Messages[i] != messages[i] {
			t.Fatalf("%+v", got.Messages)
		}
	}
}

func collectEvents(t *testing.T, ch <-chan StreamEvent) []StreamEvent {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	var got []StreamEvent
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return got
			}
			got = append(got, ev)
			if len(got) > 20 {
				t.Fatalf("too many events: %+v", got)
			}
		case <-timer.C:
			t.Fatalf("timed out reading events: %+v", got)
		}
	}
}

func sseClient(body string) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Header:        make(http.Header),
			Body:          io.NopCloser(bytes.NewReader([]byte(body))),
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	})}
}

type httpRequest struct {
	method string
	path   string
	auth   string
	kind   string
	body   []byte
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type errReader struct {
	err error
}

func (e errReader) Read([]byte) (int, error) {
	return 0, e.err
}
