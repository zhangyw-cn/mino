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

type anthropicRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Stream    bool      `json:"stream"`
	System    *string   `json:"system,omitempty"`
	Messages  []Message `json:"messages"`
}

func StreamAnthropic(ctx context.Context, client *http.Client, baseURL, key, model string, messages []Message) (Upstream, *Error) {
	payload, apiErr := anthropicPayload(model, messages)
	if apiErr != nil {
		return Upstream{}, apiErr
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return Upstream{}, upstreamErr(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", key)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := client.Do(req)
	if err != nil {
		return Upstream{}, upstreamErr(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return Upstream{}, &Error{Status: 502, Message: fmt.Sprintf("上游请求失败（%d）", resp.StatusCode)}
	}
	ch := make(chan StreamEvent)
	go readAnthropic(ctx, resp.Body, ch)
	return Upstream{Status: resp.StatusCode, Events: ch}, nil
}

func anthropicPayload(model string, messages []Message) ([]byte, *Error) {
	var systems []string
	rest := make([]Message, 0, len(messages))
	for _, m := range messages {
		if m.Role == "system" {
			systems = append(systems, m.Content)
			continue
		}
		rest = append(rest, m)
	}
	merged := mergeAnthropicMessages(rest)
	if len(merged) == 0 || merged[0].Role != "user" {
		return nil, &Error{Status: 400, Message: "消息顺序无法提交给 Anthropic"}
	}
	body := anthropicRequest{
		Model:     model,
		MaxTokens: 4096,
		Stream:    true,
		Messages:  merged,
	}
	if systems != nil {
		system := strings.Join(systems, "\n\n")
		body.System = &system
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, upstreamErr(err)
	}
	return payload, nil
}

func mergeAnthropicMessages(messages []Message) []Message {
	if len(messages) == 0 {
		return nil
	}
	merged := make([]Message, 0, len(messages))
	for _, m := range messages {
		if n := len(merged); n > 0 && merged[n-1].Role == m.Role {
			merged[n-1].Content += "\n\n" + m.Content
			continue
		}
		merged = append(merged, m)
	}
	return merged
}

func readAnthropic(ctx context.Context, body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()
	stop := context.AfterFunc(ctx, func() { _ = body.Close() })
	defer stop()

	sc := bufio.NewScanner(body)
	for {
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		event, data, ok := nextSSE(sc)
		if errors.Is(ctx.Err(), context.Canceled) {
			return
		}
		if !ok {
			if ev, send := streamReadFailure(ctx, sc.Err()); send {
				trySend(ctx, ch, ev)
			}
			return
		}
		ev, terminal, skip := anthropicEvent(event, data)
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

func anthropicEvent(event, data string) (StreamEvent, bool, bool) {
	switch event {
	case "message_stop":
		return StreamEvent{Done: true}, true, false
	case "error":
		return StreamEvent{ErrMsg: "上游请求失败"}, true, false
	case "content_block_delta":
		text, ok := anthropicTextDelta(data)
		if !ok {
			return StreamEvent{}, false, true
		}
		return StreamEvent{Delta: text}, false, false
	default:
		return StreamEvent{}, false, true
	}
}

func anthropicTextDelta(data string) (string, bool) {
	var payload struct {
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	}
	if err := json.Unmarshal([]byte(data), &payload); err != nil {
		return "", false
	}
	if payload.Delta.Type != "text_delta" || payload.Delta.Text == "" {
		return "", false
	}
	return payload.Delta.Text, true
}
