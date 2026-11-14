package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type openAIRequest struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []Message `json:"messages"`
}

func StreamOpenAI(ctx context.Context, client *http.Client, baseURL, key, model string, messages []Message) (Upstream, *Error) {
	payload, err := json.Marshal(openAIRequest{
		Model:    model,
		Stream:   true,
		Messages: messages,
	})
	if err != nil {
		return Upstream{}, upstreamErr(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return Upstream{}, upstreamErr(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return Upstream{}, upstreamErr(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return Upstream{}, &Error{Status: 502, Message: fmt.Sprintf("上游请求失败（%d）", resp.StatusCode)}
	}
	ch := make(chan StreamEvent)
	go readOpenAI(ctx, resp.Body, ch)
	return Upstream{Status: resp.StatusCode, Events: ch}, nil
}

func readOpenAI(ctx context.Context, body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()
	stop := context.AfterFunc(ctx, func() { _ = body.Close() })
	defer stop()

	sc := bufio.NewScanner(body)
	for {
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		_, data, ok := nextSSE(sc)
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		if !ok {
			if ev, send := streamReadFailure(ctx, sc.Err()); send {
				trySend(ctx, ch, ev)
			}
			return
		}
		ev, terminal, skip := openAIEvent(data)
		if skip {
			continue
		}
		if !trySend(ctx, ch, ev) {
			return
		}
		if terminal {
			return
		}
	}
}

func streamReadFailure(ctx context.Context, err error) (StreamEvent, bool) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return StreamEvent{}, false
	}
	if isTimeout(err) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return StreamEvent{ErrMsg: "上游超时"}, true
	}
	if err == nil {
		return StreamEvent{Done: true}, true
	}
	return StreamEvent{ErrMsg: "上游请求失败"}, true
}

func trySend(ctx context.Context, ch chan<- StreamEvent, ev StreamEvent) bool {
	if errors.Is(ctx.Err(), context.Canceled) {
		return false
	}
	// The deadline already closed ctx.Done(). Selecting on it would drop the timeout.
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		ch <- ev
		return true
	}
	select {
	case ch <- ev:
		return true
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.Canceled) {
			return false
		}
		ch <- ev
		return true
	}
}

func openAIEvent(data string) (StreamEvent, bool, bool) {
	if strings.TrimSpace(data) == "[DONE]" {
		return StreamEvent{Done: true}, true, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &obj); err != nil || obj == nil {
		return StreamEvent{}, false, true
	}
	if raw, ok := obj["error"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return StreamEvent{ErrMsg: "上游请求失败"}, true, false
	}
	rawChoices, ok := obj["choices"]
	if !ok {
		return StreamEvent{}, false, true
	}
	var choices []struct {
		Delta struct {
			Content json.RawMessage `json:"content"`
		} `json:"delta"`
	}
	if err := json.Unmarshal(rawChoices, &choices); err != nil || len(choices) == 0 {
		return StreamEvent{}, false, true
	}
	content, ok := jsonString(choices[0].Delta.Content)
	if !ok || content == "" {
		return StreamEvent{}, false, true
	}
	return StreamEvent{Delta: content}, false, false
}
