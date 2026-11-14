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

	"github.com/zhangyw-cn/mino/internal/ui"
)

func TestDevLLM(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, body := devJSON(t, http.MethodGet, ts.URL+"/api/dev/llm/settings", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(body, `"keyConfigured":false`) || !strings.Contains(body, `"protocol":"openai-completions"`) || !strings.Contains(body, `"models":[]`) {
		t.Fatalf("settings %s", body)
	}
	if strings.Contains(body, "apiKey") {
		t.Fatalf("settings leaked apiKey: %s", body)
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/llm/chat", `{"model":"x","messages":[{"role":"user","content":"hi"}]}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "不能指定模型") {
		t.Fatalf("model status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/llm/chat", `{"messages":[{"role":"user","content":"do-not-log-this-message"}]}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "尚未填写 API 地址") {
		t.Fatalf("missing url status %d body %s", res.StatusCode, body)
	}
	logged := logs.String()
	if !strings.Contains(logged, "400") || !strings.Contains(logged, "尚未填写 API 地址") {
		t.Fatalf("pre-stream log %q", logged)
	}
	if strings.Contains(logged, "do-not-log-this-message") || strings.Contains(logged, "sk-test") {
		t.Fatalf("pre-stream log leaked %q", logged)
	}

	putBody := `{"displayName":"N","baseUrl":"https://example.com/v1","protocol":"openai-completions","apiKey":"sk-test"}`
	res, body = devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", putBody)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"keyConfigured":true`) || strings.Contains(body, "sk-test") || strings.Contains(body, "apiKey") {
		t.Fatalf("put key status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", `{"displayName":"N","baseUrl":"https://example.com/v1","protocol":"openai-completions"}`)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"keyConfigured":true`) || strings.Contains(body, "sk-test") {
		t.Fatalf("put keep status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", `{"displayName":"N","baseUrl":"https://example.com/v1","protocol":"openai-completions","apiKey":null}`)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"keyConfigured":false`) || strings.Contains(body, "sk-test") {
		t.Fatalf("put clear status %d body %s", res.StatusCode, body)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"alpha\"}}]}\n\n"+
			"data: {\"choices\":[{\"delta\":{\"content\":\"beta\"}}]}\n\n"+
			"data: [DONE]\n\n")
	}))
	defer upstream.Close()

	saved := `{"displayName":"N","baseUrl":"` + upstream.URL + `","protocol":"openai-completions","apiKey":"sk-test","models":[{"id":"model-id-one","name":"One"}],"defaultModel":"model-id-one"}`
	res, body = devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", saved)
	if res.StatusCode != http.StatusOK || strings.Contains(body, "sk-test") {
		t.Fatalf("save upstream status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/llm/chat", `{"messages":[{"role":"user","content":"stream-user-text"}]}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("chat status %d body %s", res.StatusCode, body)
	}
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("content type %q", res.Header.Get("Content-Type"))
	}
	if res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache %q", res.Header.Get("Cache-Control"))
	}
	alpha := strings.Index(body, "event: delta\ndata: {\"text\":\"alpha\"}\n\n")
	beta := strings.Index(body, "event: delta\ndata: {\"text\":\"beta\"}\n\n")
	done := strings.Index(body, "event: done\ndata: {}\n\n")
	if alpha < 0 || beta < alpha || done < beta {
		t.Fatalf("sse body:\n%s", body)
	}
	logged = logs.String()
	if !strings.Contains(logged, "protocol=openai-completions") || !strings.Contains(logged, "model=model-id-one") || !strings.Contains(logged, "status=200") || !strings.Contains(logged, "duration=") {
		t.Fatalf("chat log %q", logged)
	}
	if strings.Contains(logged, "sk-test") || strings.Contains(logged, "stream-user-text") {
		t.Fatalf("chat log leaked %q", logged)
	}

	hit := make(chan struct{})
	canceled := make(chan struct{})
	holding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(hit)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-time.After(3 * time.Second):
		}
	}))
	defer holding.Close()

	saved = `{"displayName":"N","baseUrl":"` + holding.URL + `","protocol":"openai-completions","apiKey":"sk-test","models":[{"id":"model-id-one","name":"One"}],"defaultModel":"model-id-one"}`
	res, body = devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", saved)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("save holding status %d body %s", res.StatusCode, body)
	}

	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/dev/llm/chat", strings.NewReader(`{"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	go func() {
		res, err := http.DefaultClient.Do(req)
		if res != nil {
			res.Body.Close()
		}
		_ = err
		close(finished)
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
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("client did not return")
	}
	if strings.Contains(logs.String(), "sk-test") || strings.Contains(logs.String(), "上游请求失败") || strings.Count(logs.String(), "llm chat protocol=") != 1 {
		t.Fatalf("cancel log %q", logs.String())
	}

	res, err = http.Get(ts.URL + "/api/dev/resource/sdk/llm.js")
	if err != nil {
		t.Fatal(err)
	}
	sdk, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("sdk status %d", res.StatusCode)
	}
	if res.Header.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("sdk type %q", res.Header.Get("Content-Type"))
	}
	if res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("sdk cache %q", res.Header.Get("Cache-Control"))
	}
	want, err := ui.FS.ReadFile("dist/sdk/llm.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sdk, want) {
		t.Fatalf("sdk len %d want %d", len(sdk), len(want))
	}
}

func TestDevLLMMissingKeyAndDefault(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, body := devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", `{"displayName":"N","baseUrl":"https://example.com/v1","protocol":"openai-completions"}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("put status %d body %s", res.StatusCode, body)
	}
	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/llm/chat", `{"messages":[{"role":"user","content":"hi"}]}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "尚未填写 API 密钥") {
		t.Fatalf("missing key status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", `{"displayName":"N","baseUrl":"https://example.com/v1","protocol":"openai-completions","apiKey":"sk-test"}`)
	if res.StatusCode != http.StatusOK || strings.Contains(body, "sk-test") {
		t.Fatalf("put key status %d body %s", res.StatusCode, body)
	}
	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/llm/chat", `{"messages":[{"role":"user","content":"hi"}]}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "尚未设置默认模型") {
		t.Fatalf("missing default status %d body %s", res.StatusCode, body)
	}
}

func TestDevLLMSettingsBodyLimit(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, body := devJSON(t, http.MethodPut, ts.URL+"/api/dev/llm/settings", strings.Repeat("x", 1<<20+1))
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "请求无效") {
		t.Fatalf("oversize status %d body %s", res.StatusCode, body)
	}
}

func devJSON(t *testing.T, method, url, payload string) (*http.Response, string) {
	t.Helper()
	var reader io.Reader
	if payload != "" {
		reader = strings.NewReader(payload)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if payload != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return res, string(data)
}
