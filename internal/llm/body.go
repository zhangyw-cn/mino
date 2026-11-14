package llm

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func ParseSaveBody(raw []byte) (SaveRequest, *Error) {
	obj, apiErr := oneJSONObject(raw)
	if apiErr != nil {
		return SaveRequest{}, apiErr
	}
	for key := range obj {
		switch key {
		case "displayName", "baseUrl", "protocol", "models", "defaultModel", "apiKey":
		default:
			return SaveRequest{}, invalidBody()
		}
	}
	var req SaveRequest
	if apiErr := setString(obj, "displayName", &req.DisplayName); apiErr != nil {
		return SaveRequest{}, apiErr
	}
	if apiErr := setString(obj, "baseUrl", &req.BaseURL); apiErr != nil {
		return SaveRequest{}, apiErr
	}
	if apiErr := setString(obj, "protocol", &req.Protocol); apiErr != nil {
		return SaveRequest{}, apiErr
	}
	if apiErr := setString(obj, "defaultModel", &req.DefaultModel); apiErr != nil {
		return SaveRequest{}, apiErr
	}
	if rawModels, ok := obj["models"]; ok {
		models, apiErr := parseModelList(rawModels)
		if apiErr != nil {
			return SaveRequest{}, apiErr
		}
		req.Models = models
	}
	keyOp, key, apiErr := parseAPIKey(obj)
	if apiErr != nil {
		return SaveRequest{}, apiErr
	}
	req.KeyOp = keyOp
	req.Key = key
	return req, nil
}

func ParseChatBody(raw []byte) ([]Message, *Error) {
	if len(raw) > 1<<20 {
		return nil, invalidBody()
	}
	obj, apiErr := oneJSONObject(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if _, ok := obj["model"]; ok {
		return nil, &Error{Status: 400, Message: "不能指定模型"}
	}
	for key := range obj {
		if key != "messages" {
			return nil, invalidBody()
		}
	}
	rawMessages, ok := obj["messages"]
	if !ok {
		return nil, &Error{Status: 400, Message: "messages 不能为空"}
	}
	return parseMessages(rawMessages)
}

func parseAPIKey(obj map[string]json.RawMessage) (KeyOp, string, *Error) {
	raw, ok := obj["apiKey"]
	if !ok {
		return KeyKeep, "", nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return KeyClear, "", nil
	}
	value, ok := jsonString(raw)
	if !ok {
		return KeyKeep, "", invalidBody()
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return KeyKeep, "", nil
	}
	return KeyReplace, value, nil
}

func parseModelList(raw json.RawMessage) ([]Model, *Error) {
	items, ok := jsonArray(raw)
	if !ok {
		return nil, invalidBody()
	}
	models := make([]Model, len(items))
	for i, item := range items {
		fields, ok := jsonObject(item)
		if !ok || len(fields) != 2 {
			return nil, invalidBody()
		}
		idRaw, okID := fields["id"]
		nameRaw, okName := fields["name"]
		if !okID || !okName {
			return nil, invalidBody()
		}
		id, ok := jsonString(idRaw)
		if !ok {
			return nil, invalidBody()
		}
		name, ok := jsonString(nameRaw)
		if !ok {
			return nil, invalidBody()
		}
		models[i] = Model{ID: id, Name: name}
	}
	return models, nil
}

func parseMessages(raw json.RawMessage) ([]Message, *Error) {
	items, ok := jsonArray(raw)
	if !ok || len(items) == 0 {
		return nil, &Error{Status: 400, Message: "messages 不能为空"}
	}
	messages := make([]Message, len(items))
	hasUser := false
	for i, item := range items {
		fields, ok := jsonObject(item)
		if !ok {
			return nil, invalidBody()
		}
		for key := range fields {
			if key != "role" && key != "content" {
				return nil, invalidBody()
			}
		}
		role, ok := jsonString(fields["role"])
		if !ok || (role != "system" && role != "user" && role != "assistant") {
			return nil, &Error{Status: 400, Message: "消息角色无效"}
		}
		content, ok := jsonString(fields["content"])
		if !ok {
			return nil, &Error{Status: 400, Message: "消息内容必须是字符串"}
		}
		if role == "user" {
			hasUser = true
		}
		messages[i] = Message{Role: role, Content: content}
	}
	if !hasUser {
		return nil, &Error{Status: 400, Message: "至少要有一条 user 消息"}
	}
	return messages, nil
}

func setString(obj map[string]json.RawMessage, key string, dst *string) *Error {
	raw, ok := obj[key]
	if !ok {
		return nil
	}
	value, ok := jsonString(raw)
	if !ok {
		return invalidBody()
	}
	*dst = value
	return nil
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

func jsonArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '[' {
		return nil, false
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, false
	}
	if items == nil {
		items = []json.RawMessage{}
	}
	return items, true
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
	return &Error{Status: 400, Message: "请求无效"}
}
