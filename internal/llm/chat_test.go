package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOpenChat(t *testing.T) {
	t.Parallel()

	t.Run("openai", func(t *testing.T) {
		t.Parallel()

		gotModel := make(chan string, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			gotModel <- body.Model
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		}))
		t.Cleanup(srv.Close)

		root := t.TempDir()
		saveOpenChat(t, root, srv.URL, ProtocolOpenAI)

		chat, apiErr := OpenChat(context.Background(), root, []Message{{Role: "user", Content: "hi"}})
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if chat.Events == nil {
			t.Fatal("nil channel")
		}
		if chat.Protocol != "openai-completions" || chat.Model != "m" || chat.UpstreamStatus != 200 {
			t.Fatalf("%+v", chat)
		}
		select {
		case model := <-gotModel:
			if model != "m" {
				t.Fatalf("model %q", model)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("server did not record a model")
		}
		collectEvents(t, chat.Events)
	})

	t.Run("missing", func(t *testing.T) {
		t.Parallel()

		chat, apiErr := OpenChat(context.Background(), t.TempDir(), []Message{{Role: "user", Content: "hi"}})
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "尚未填写 API 地址" {
			t.Fatalf("%#v", apiErr)
		}
		if chat.Events != nil {
			t.Fatal("expected nil channel")
		}
	})

	t.Run("anthropicOrder", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		root := t.TempDir()
		saveOpenChat(t, root, srv.URL, ProtocolAnthropic)

		chat, apiErr := OpenChat(context.Background(), root, []Message{
			{Role: "system", Content: "s"},
			{Role: "assistant", Content: "a"},
		})
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "消息顺序无法提交给 Anthropic" {
			t.Fatalf("%#v", apiErr)
		}
		if chat.Events != nil {
			t.Fatal("expected nil channel")
		}
	})
}

func saveOpenChat(t *testing.T, root, baseURL, protocol string) {
	t.Helper()
	_, err := SaveSettings(root, SaveRequest{
		DisplayName:  "N",
		BaseURL:      baseURL,
		Protocol:     protocol,
		DefaultModel: "m",
		Models:       []Model{{ID: "m", Name: "M"}},
		KeyOp:        KeyReplace,
		Key:          "sk-test",
	})
	if err != nil {
		t.Fatal(err)
	}
}
