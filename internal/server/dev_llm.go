package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/zhangyw-cn/mino/internal/llm"
	"github.com/zhangyw-cn/mino/internal/ui"
)

type llmPublicSettings struct {
	DisplayName   string      `json:"displayName"`
	BaseURL       string      `json:"baseUrl"`
	Protocol      string      `json:"protocol"`
	KeyConfigured bool        `json:"keyConfigured"`
	DefaultModel  string      `json:"defaultModel"`
	Models        []llm.Model `json:"models"`
}

type llmDelta struct {
	Text string `json:"text"`
}

type llmStreamError struct {
	Error string `json:"error"`
}

func (s *Server) getLLMSettings(w http.ResponseWriter, _ *http.Request) {
	settings, err := llm.LoadSettings(s.root)
	if err != nil {
		writeLLMError(w, asLLMError(err, "无法读取模型配置"))
		return
	}
	writeJSON(w, publicLLMSettings(settings))
}

func (s *Server) putLLMSettings(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		writeLLMError(w, &llm.Error{Status: http.StatusBadRequest, Message: "请求无效"})
		return
	}
	req, apiErr := llm.ParseSaveBody(raw)
	if apiErr != nil {
		writeLLMError(w, apiErr)
		return
	}
	settings, err := llm.SaveSettings(s.root, req)
	if err != nil {
		writeLLMError(w, asLLMError(err, "无法写入配置"))
		return
	}
	writeJSON(w, publicLLMSettings(settings))
}

func (s *Server) postLLMChat(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil {
		writeLLMError(w, &llm.Error{Status: http.StatusBadRequest, Message: "请求无效"})
		return
	}
	messages, apiErr := llm.ParseChatBody(raw)
	if apiErr != nil {
		logLLMError(apiErr)
		writeLLMError(w, apiErr)
		return
	}
	chat, apiErr := llm.OpenChat(r.Context(), s.root, messages)
	if apiErr != nil {
		logLLMError(apiErr)
		writeLLMError(w, apiErr)
		return
	}
	if chat.Events == nil {
		replyWithoutEvents(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	for {
		if r.Context().Err() != nil {
			logLLMChat(chat, started)
			return
		}
		select {
		case <-r.Context().Done():
			logLLMChat(chat, started)
			return
		case ev, ok := <-chat.Events:
			if !ok {
				logLLMChat(chat, started)
				return
			}
			switch {
			case ev.ErrMsg != "":
				writeSSE(w, flusher, "error", llmStreamError{Error: ev.ErrMsg})
				logLLMChat(chat, started)
				return
			case ev.Done:
				writeSSE(w, flusher, "done", struct{}{})
				logLLMChat(chat, started)
				return
			case ev.Delta != "":
				writeSSE(w, flusher, "delta", llmDelta{Text: ev.Delta})
			}
		}
	}
}

// replyWithoutEvents handles OpenChat returning no event channel.
// A canceled request is left unanswered. An active request gets the pre-stream 502.
func replyWithoutEvents(w http.ResponseWriter, r *http.Request) {
	if r.Context().Err() != nil {
		return
	}
	apiErr := &llm.Error{Status: http.StatusBadGateway, Message: "上游请求失败"}
	logLLMError(apiErr)
	writeLLMError(w, apiErr)
}

func (s *Server) llmSDK(w http.ResponseWriter, _ *http.Request) {
	data, err := ui.FS.ReadFile("dist/sdk/llm.js")
	if err != nil {
		http.Error(w, "embedded UI unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func publicLLMSettings(settings llm.Settings) llmPublicSettings {
	models := settings.Models
	if models == nil {
		models = []llm.Model{}
	}
	return llmPublicSettings{
		DisplayName:   settings.DisplayName,
		BaseURL:       settings.BaseURL,
		Protocol:      settings.Protocol,
		KeyConfigured: settings.KeyConfigured,
		DefaultModel:  settings.DefaultModel,
		Models:        models,
	}
}

func writeLLMError(w http.ResponseWriter, apiErr *llm.Error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: apiErr.Message})
}

func asLLMError(err error, fallback string) *llm.Error {
	var apiErr *llm.Error
	if errors.As(err, &apiErr) && apiErr != nil {
		return apiErr
	}
	return &llm.Error{Status: http.StatusInternalServerError, Message: fallback}
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	if flusher != nil {
		flusher.Flush()
	}
}

func logLLMError(apiErr *llm.Error) {
	log.Printf("llm chat error status=%d message=%s", apiErr.Status, apiErr.Message)
}

func logLLMChat(chat llm.Chat, started time.Time) {
	log.Printf("llm chat protocol=%s model=%s status=%d duration=%s", chat.Protocol, chat.Model, chat.UpstreamStatus, time.Since(started))
}
