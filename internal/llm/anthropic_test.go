package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStreamAnthropic(t *testing.T) {
	t.Parallel()

	messages := []Message{
		{Role: "system", Content: "A"},
		{Role: "system", Content: "B"},
		{Role: "user", Content: "u1"},
		{Role: "user", Content: "u2"},
		{Role: "assistant", Content: "old"},
	}
	system := "A\n\nB"
	merged := []Message{
		{Role: "user", Content: "u1\n\nu2"},
		{Role: "assistant", Content: "old"},
	}

	t.Run("deltas", func(t *testing.T) {
		t.Parallel()

		body := "" +
			"event: message_start\n" +
			"data: {\"type\":\"message_start\"}\n\n" +
			"event: content_block_start\n" +
			"data: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"thinking\"}}\n\n" +
			"event: content_block_delta\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"secret\"}}\n\n" +
			"event: content_block_stop\n" +
			"data: {\"type\":\"content_block_stop\"}\n\n" +
			"event: message_delta\n" +
			"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n" +
			"event: content_block_start\n" +
			"data: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
			"event: content_block_delta\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n" +
			"event: ping\n" +
			"data: {\"type\":\"ping\"}\n\n" +
			"event: content_block_delta\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"\"}}\n\n" +
			"event: content_block_stop\n" +
			"data: {\"type\":\"content_block_stop\"}\n\n" +
			"event: message_stop\n" +
			"data: {\"type\":\"message_stop\"}\n\n"
		req, up, apiErr := callAnthropic(t, messages, body)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if up.Status != http.StatusOK {
			t.Fatalf("status %d", up.Status)
		}
		if req.method != http.MethodPost {
			t.Fatalf("method %s", req.method)
		}
		if req.path != "/v1/messages" {
			t.Fatalf("path %s", req.path)
		}
		if req.key != "sk-test" {
			t.Fatalf("key %s", req.key)
		}
		if req.version != "2023-06-01" {
			t.Fatalf("version %s", req.version)
		}
		if req.kind != "application/json" {
			t.Fatalf("content-type %s", req.kind)
		}
		assertAnthropicRequest(t, req.body, &system, merged)

		got := collectEvents(t, up.Events)
		want := []StreamEvent{
			{Delta: "hi"},
			{Done: true},
		}
		assertEvents(t, got, want)
	})

	t.Run("noSystem", func(t *testing.T) {
		t.Parallel()

		plain := []Message{
			{Role: "user", Content: "u1"},
			{Role: "assistant", Content: "old"},
		}
		req, up, apiErr := callAnthropic(t, plain, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		assertAnthropicRequest(t, req.body, nil, plain)
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{{Done: true}})
	})

	t.Run("systemBetween", func(t *testing.T) {
		t.Parallel()

		input := []Message{
			{Role: "user", Content: "u1"},
			{Role: "system", Content: "S"},
			{Role: "user", Content: "u2"},
			{Role: "assistant", Content: "a1"},
			{Role: "assistant", Content: "a2"},
		}
		wantSystem := "S"
		wantMessages := []Message{
			{Role: "user", Content: "u1\n\nu2"},
			{Role: "assistant", Content: "a1\n\na2"},
		}
		req, up, apiErr := callAnthropic(t, input, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		assertAnthropicRequest(t, req.body, &wantSystem, wantMessages)
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{{Done: true}})
	})

	t.Run("assistantFirst", func(t *testing.T) {
		t.Parallel()

		input := []Message{
			{Role: "system", Content: "A"},
			{Role: "system", Content: "B"},
			{Role: "assistant", Content: "old"},
		}
		assertAnthropicRejected(t, input)
	})

	t.Run("onlySystem", func(t *testing.T) {
		t.Parallel()

		input := []Message{
			{Role: "system", Content: "A"},
			{Role: "system", Content: "B"},
		}
		assertAnthropicRejected(t, input)
	})

	t.Run("unauthorized", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		t.Cleanup(srv.Close)

		up, apiErr := StreamAnthropic(context.Background(), srv.Client(), srv.URL, "sk-test", "m", messages)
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
		up, apiErr := StreamAnthropic(ctx, http.DefaultClient, "http://127.0.0.1:1", "sk-test", "m", messages)
		if apiErr != nil || up.Events != nil || up.Status != 0 {
			t.Fatalf("%+v %#v", up, apiErr)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		})}
		up, apiErr := StreamAnthropic(context.Background(), client, "http://example.test", "sk-test", "m", messages)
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
		up, apiErr := StreamAnthropic(context.Background(), client, "http://example.test", "sk-test", "m", messages)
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
			"event: content_block_delta\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n" +
			"event: error\n" +
			"data: {\"type\":\"error\",\"error\":{\"message\":\"bad\"}}\n\n" +
			"event: content_block_delta\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n" +
			"event: message_stop\n" +
			"data: {\"type\":\"message_stop\"}\n\n"
		up, apiErr := StreamAnthropic(context.Background(), sseClient(body), "http://example.test", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if up.Status != http.StatusOK {
			t.Fatalf("status %d", up.Status)
		}
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{
			{Delta: "hi"},
			{ErrMsg: "上游请求失败"},
		})
	})

	t.Run("eof", func(t *testing.T) {
		t.Parallel()

		body := "event: content_block_delta\n" +
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n"
		up, apiErr := StreamAnthropic(context.Background(), sseClient(body), "http://example.test", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{
			{Delta: "hi"},
			{Done: true},
		})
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
		up, apiErr := StreamAnthropic(ctx, client, "http://example.test", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if _, err := io.WriteString(pw, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n"); err != nil {
			t.Fatal(err)
		}
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case ev, ok := <-up.Events:
			if !ok || ev != (StreamEvent{Delta: "hi"}) {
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
		up, apiErr := StreamAnthropic(context.Background(), client, "http://example.test", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{{ErrMsg: "上游超时"}})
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
		up, apiErr := StreamAnthropic(context.Background(), client, "http://example.test", "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{{ErrMsg: "上游请求失败"}})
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
		up, apiErr := StreamAnthropic(ctx, srv.Client(), srv.URL, "sk-test", "m", messages)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if up.Status != http.StatusOK {
			t.Fatalf("status %d", up.Status)
		}
		<-ctx.Done()
		time.Sleep(100 * time.Millisecond)
		assertEvents(t, collectEvents(t, up.Events), []StreamEvent{{ErrMsg: "上游超时"}})
	})
}

func callAnthropic(t *testing.T, messages []Message, sse string) (anthropicHTTP, Upstream, *Error) {
	t.Helper()

	got := make(chan anthropicHTTP, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		got <- anthropicHTTP{
			method:  r.Method,
			path:    r.URL.Path,
			key:     r.Header.Get("x-api-key"),
			version: r.Header.Get("anthropic-version"),
			kind:    r.Header.Get("Content-Type"),
			body:    body,
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, sse)
	}))
	t.Cleanup(srv.Close)

	up, apiErr := StreamAnthropic(context.Background(), srv.Client(), srv.URL, "sk-test", "m", messages)
	if apiErr != nil {
		return anthropicHTTP{}, up, apiErr
	}
	return <-got, up, nil
}

func assertAnthropicRejected(t *testing.T, messages []Message) {
	t.Helper()

	called := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	up, apiErr := StreamAnthropic(context.Background(), srv.Client(), srv.URL, "sk-test", "m", messages)
	if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "消息顺序无法提交给 Anthropic" {
		t.Fatalf("%#v", apiErr)
	}
	if up.Events != nil || up.Status != 0 {
		t.Fatalf("%+v", up)
	}
	select {
	case <-called:
		t.Fatal("upstream was called")
	case <-time.After(50 * time.Millisecond):
	}
}

func assertAnthropicRequest(t *testing.T, raw []byte, system *string, messages []Message) {
	t.Helper()

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]struct{}{
		"model":      {},
		"max_tokens": {},
		"stream":     {},
		"messages":   {},
	}
	if system != nil {
		allowed["system"] = struct{}{}
	}
	for key := range obj {
		if _, ok := allowed[key]; !ok {
			t.Fatalf("unexpected field %s", key)
		}
	}
	if len(obj) != len(allowed) {
		t.Fatalf("fields %#v", obj)
	}
	var got struct {
		Model     string    `json:"model"`
		MaxTokens int       `json:"max_tokens"`
		Stream    bool      `json:"stream"`
		System    *string   `json:"system"`
		Messages  []Message `json:"messages"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Model != "m" || got.MaxTokens != 4096 || !got.Stream {
		t.Fatalf("%+v", got)
	}
	if system == nil {
		if _, ok := obj["system"]; ok || got.System != nil {
			t.Fatalf("system %#v", got.System)
		}
	} else if got.System == nil || *got.System != *system {
		t.Fatalf("system %#v", got.System)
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

func assertEvents(t *testing.T, got, want []StreamEvent) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%+v", got)
		}
	}
}

type anthropicHTTP struct {
	method  string
	path    string
	key     string
	version string
	kind    string
	body    []byte
}
