package llm

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseSaveBody(t *testing.T) {
	t.Parallel()

	valid := `{
		"displayName": "  N  ",
		"baseUrl": "https://a.example/v1/",
		"protocol": "openai-completions",
		"defaultModel": "m",
		"models": [{"name": " M ", "id": " m "}]
	}`
	got, apiErr := ParseSaveBody([]byte(valid))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got.DisplayName != "  N  " || got.BaseURL != "https://a.example/v1/" || got.Protocol != ProtocolOpenAI || got.DefaultModel != "m" {
		t.Fatalf("%+v", got)
	}
	if got.KeyOp != KeyKeep || got.Key != "" {
		t.Fatalf("key %+v", got)
	}
	if len(got.Models) != 1 || got.Models[0] != (Model{ID: " m ", Name: " M "}) {
		t.Fatalf("models %+v", got.Models)
	}

	kept, apiErr := ParseSaveBody([]byte(`{"displayName":"N","apiKey":"   "}`))
	if apiErr != nil || kept.KeyOp != KeyKeep || kept.Key != "" || kept.DisplayName != "N" {
		t.Fatalf("%+v %v", kept, apiErr)
	}
	cleared, apiErr := ParseSaveBody([]byte(`{"apiKey":null}`))
	if apiErr != nil || cleared.KeyOp != KeyClear || cleared.Key != "" {
		t.Fatalf("%+v %v", cleared, apiErr)
	}
	replaced, apiErr := ParseSaveBody([]byte(`{"apiKey":"  sk  "}`))
	if apiErr != nil || replaced.KeyOp != KeyReplace || replaced.Key != "sk" {
		t.Fatalf("%+v %v", replaced, apiErr)
	}

	invalid := []string{
		`{"nope":1,"apiKey":1}`,
		`{"apiKey":1}`,
		`{"apiKey":true}`,
		`{"apiKey":{}}`,
		`{"displayName":1}`,
		`{"baseUrl":null}`,
		`{"protocol":["openai-completions"]}`,
		`{"defaultModel":1}`,
		`{"models":"m"}`,
		`{"models":null}`,
		`{"models":[1]}`,
		`{"models":[null]}`,
		`{"models":[{"id":"m"}]}`,
		`{"models":[{"id":1,"name":"M"}]}`,
		`{"models":[{"id":"m","name":1}]}`,
		`{"models":[{"id":"m","name":"M","extra":1}]}`,
		`{}{}`,
		`{"displayName":"N"}{"displayName":"M"}`,
		`{"displayName":"N"}]`,
		`null`,
		`[]`,
		``,
		`{"displayName":"N",}`,
	}
	for _, raw := range invalid {
		_, apiErr := ParseSaveBody([]byte(raw))
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "请求无效" {
			t.Fatalf("%s: %#v", raw, apiErr)
		}
	}
}

func TestParseChatBody(t *testing.T) {
	t.Parallel()

	got, apiErr := ParseChatBody([]byte(`{"messages":[{"role":"system","content":" s "},{"role":"user","content":""},{"role":"assistant","content":"ok"}]}`))
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := []Message{
		{Role: "system", Content: " s "},
		{Role: "user", Content: ""},
		{Role: "assistant", Content: "ok"},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%+v", got)
		}
	}

	emptyUser, apiErr := ParseChatBody([]byte(`{"messages":[{"role":"user","content":""}]}`))
	if apiErr != nil || len(emptyUser) != 1 || emptyUser[0] != (Message{Role: "user", Content: ""}) {
		t.Fatalf("%+v %v", emptyUser, apiErr)
	}

	cases := []struct {
		raw  string
		want string
	}{
		{`{"model":"x","messages":[{"role":"user","content":"hi"}]}`, "不能指定模型"},
		{`{"extra":1,"model":"x"}`, "不能指定模型"},
		{`{"model":null}`, "不能指定模型"},
		{`{"extra":1}`, "请求无效"},
		{`{"Messages":[{"role":"user","content":"hi"}]}`, "请求无效"},
		{`{"messages":[{"role":"user","content":"hi","x":1}]}`, "请求无效"},
		{`{"messages":[1]}`, "请求无效"},
		{`{"messages":[null]}`, "请求无效"},
		{`{"messages":["user"]}`, "请求无效"},
		{`{"messages":[{"role":"user","content":"hi"}]}{}`, "请求无效"},
		{`{"model":"x"}{"extra":1}`, "请求无效"},
		{`{"messages":[{"role":"user","content":"hi"}]}]`, "请求无效"},
		{`null`, "请求无效"},
		{`[]`, "请求无效"},
		{``, "请求无效"},
		{`{"messages":[]}`, "messages 不能为空"},
		{`{}`, "messages 不能为空"},
		{`{"messages":null}`, "messages 不能为空"},
		{`{"messages":{}}`, "messages 不能为空"},
		{`{"messages":[{"content":"hi"}]}`, "消息角色无效"},
		{`{"messages":[{"role":1,"content":"hi"}]}`, "消息角色无效"},
		{`{"messages":[{"role":null,"content":"hi"}]}`, "消息角色无效"},
		{`{"messages":[{"role":"tool","content":"hi"}]}`, "消息角色无效"},
		{`{"messages":[{"role":" user ","content":"hi"}]}`, "消息角色无效"},
		{`{"messages":[{"role":"nope","content":1}]}`, "消息角色无效"},
		{`{"messages":[{"role":"user","content":1}]}`, "消息内容必须是字符串"},
		{`{"messages":[{"role":"user"}]}`, "消息内容必须是字符串"},
		{`{"messages":[{"role":"user","content":null}]}`, "消息内容必须是字符串"},
		{`{"messages":[{"role":"system","content":"s"}]}`, "至少要有一条 user 消息"},
		{`{"messages":[{"role":"system","content":"s"},{"role":"assistant","content":"a"}]}`, "至少要有一条 user 消息"},
	}
	for _, tc := range cases {
		_, apiErr := ParseChatBody([]byte(tc.raw))
		if apiErr == nil || apiErr.Status != 400 || apiErr.Message != tc.want {
			t.Fatalf("%s: %#v", tc.raw, apiErr)
		}
	}

	oversized := bytes.Repeat([]byte("a"), 1<<20+1)
	_, apiErr = ParseChatBody(oversized)
	if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "请求无效" {
		t.Fatalf("oversize %#v", apiErr)
	}
	named := []byte(`{"model":"x","pad":"` + strings.Repeat("a", 1<<20) + `"}`)
	_, apiErr = ParseChatBody(named)
	if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "请求无效" {
		t.Fatalf("oversize model %#v", apiErr)
	}
}
