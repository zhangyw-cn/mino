package llm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingFiles(t *testing.T) {
	root := t.TempDir()
	got, err := LoadSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Protocol != ProtocolOpenAI || got.KeyConfigured || got.DisplayName != "" || got.DefaultModel != "" || len(got.Models) != 0 {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "llm.toml")); !os.IsNotExist(err) {
		t.Fatal("load created llm.toml")
	}
	_, apiErr := ReadSnapshot(root)
	if apiErr == nil || apiErr.Status != 400 || apiErr.Message != "尚未填写 API 地址" {
		t.Fatalf("snapshot: %v", apiErr)
	}
}

func TestSaveOmitsKeyAndSetsMode(t *testing.T) {
	root := t.TempDir()
	req := SaveRequest{
		DisplayName: " DeepSeek ", BaseURL: "https://api.deepseek.com/v1/", Protocol: ProtocolOpenAI,
		Models: []Model{{ID: " deepseek-chat ", Name: " DeepSeek Chat "}}, DefaultModel: "deepseek-chat",
		KeyOp: KeyReplace, Key: " sk-test ",
	}
	got, err := SaveSettings(root, req)
	if err != nil {
		t.Fatal(err)
	}
	if !got.KeyConfigured || got.DisplayName != "DeepSeek" || got.BaseURL != "https://api.deepseek.com/v1" || got.Models[0].Name != "DeepSeek Chat" {
		t.Fatalf("%+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".mino", "llm.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-test") {
		t.Fatalf("toml contains the key: %s", raw)
	}
	info, err := os.Stat(filepath.Join(root, ".mino", "llm-key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
	snap, apiErr := ReadSnapshot(root)
	if apiErr != nil || snap.Key != "sk-test" || snap.DefaultModel != "deepseek-chat" {
		t.Fatalf("snap=%+v err=%v", snap, apiErr)
	}
}

func TestKeyOps(t *testing.T) {
	root := t.TempDir()
	base := SaveRequest{DisplayName: "N", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI, KeyOp: KeyReplace, Key: "one"}
	if _, err := SaveSettings(root, base); err != nil {
		t.Fatal(err)
	}
	base.KeyOp = KeyKeep
	base.Key = ""
	got, err := SaveSettings(root, base)
	if err != nil || !got.KeyConfigured {
		t.Fatal(got, err)
	}
	base.KeyOp = KeyClear
	got, err = SaveSettings(root, base)
	if err != nil || got.KeyConfigured {
		t.Fatal(got, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, ".mino", "llm-key")); !os.IsNotExist(statErr) {
		t.Fatal("key file remains")
	}
}

func TestSaveValidation(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name string
		req  SaveRequest
		want string
	}{
		{"name", SaveRequest{BaseURL: "https://a.example", Protocol: ProtocolOpenAI}, "显示名不能为空"},
		{"url", SaveRequest{DisplayName: "N", BaseURL: "ftp://a.example", Protocol: ProtocolOpenAI}, "API 地址无效"},
		{"protocol", SaveRequest{DisplayName: "N", BaseURL: "https://a.example", Protocol: "nope"}, "协议无效"},
		{"id", SaveRequest{DisplayName: "N", BaseURL: "https://a.example", Protocol: ProtocolOpenAI, Models: []Model{{ID: "a b", Name: "A"}}, DefaultModel: "a b"}, "模型 ID 无效"},
		{"model name", SaveRequest{DisplayName: "N", BaseURL: "https://a.example", Protocol: ProtocolOpenAI, Models: []Model{{ID: "a", Name: "  "}}, DefaultModel: "a"}, "模型名称不能为空"},
		{"dup", SaveRequest{DisplayName: "N", BaseURL: "https://a.example", Protocol: ProtocolOpenAI, Models: []Model{{ID: "a", Name: "A"}, {ID: "a", Name: "B"}}, DefaultModel: "a"}, "模型 ID 不能重复"},
		{"default", SaveRequest{DisplayName: "N", BaseURL: "https://a.example", Protocol: ProtocolOpenAI, Models: []Model{{ID: "a", Name: "A"}}, DefaultModel: "b"}, "默认模型无效"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := SaveSettings(root, tc.req)
			api, ok := err.(*Error)
			if !ok || api.Status != 400 || api.Message != tc.want {
				t.Fatalf("got %#v", err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "llm.toml")); !os.IsNotExist(err) {
		t.Fatal("invalid save created a file")
	}
}

func TestSnapshotChecks(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "llm.toml"), []byte("port = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := ReadSnapshot(root)
	if err == nil || err.Status != 500 || err.Message != "无法读取模型配置" {
		t.Fatalf("%v", err)
	}
}

func TestSaveRestoresKeyWhenTOMLRenameFails(t *testing.T) {
	cases := []struct {
		name   string
		keyOp  KeyOp
		key    string
		hadKey bool
	}{
		{name: "replace", keyOp: KeyReplace, key: "two", hadKey: true},
		{name: "clear", keyOp: KeyClear, hadKey: true},
		{name: "replace missing", keyOp: KeyReplace, key: "two", hadKey: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			seed := SaveRequest{
				DisplayName: "N", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI,
				KeyOp: KeyKeep,
			}
			if tc.hadKey {
				seed.KeyOp = KeyReplace
				seed.Key = "one"
			}
			if _, err := SaveSettings(root, seed); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, ".mino")
			tomlPath := filepath.Join(dir, "llm.toml")
			keyPath := filepath.Join(dir, "llm-key")
			oldTOML, err := os.ReadFile(tomlPath)
			if err != nil {
				t.Fatal(err)
			}
			var oldKey []byte
			if tc.hadKey {
				oldKey, err = os.ReadFile(keyPath)
				if err != nil {
					t.Fatal(err)
				}
			}

			renameLLMTOML = func(string, string) error { return os.ErrPermission }
			t.Cleanup(func() { renameLLMTOML = nil })

			_, err = SaveSettings(root, SaveRequest{
				DisplayName: "Changed", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI,
				KeyOp: tc.keyOp, Key: tc.key,
			})
			api, ok := err.(*Error)
			if !ok || api.Status != 500 || api.Message != "无法写入配置" {
				t.Fatalf("got %#v", err)
			}
			gotTOML, err := os.ReadFile(tomlPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(gotTOML) != string(oldTOML) {
				t.Fatalf("toml changed:\n%s", gotTOML)
			}
			gotKey, keyErr := os.ReadFile(keyPath)
			if tc.hadKey {
				if keyErr != nil || string(gotKey) != string(oldKey) {
					t.Fatalf("key %q err=%v", gotKey, keyErr)
				}
			} else if !os.IsNotExist(keyErr) {
				t.Fatalf("key file %q err=%v", gotKey, keyErr)
			}
			left, err := filepath.Glob(filepath.Join(dir, ".llm-*.tmp"))
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 0 {
				t.Fatalf("temp left behind: %v", left)
			}
		})
	}
}

func TestSymlinkKeyOutsideWorkspaceIsRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "secret")
	const original = "outside-secret"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".mino")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "llm-key")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := chmodKey(root); err == nil {
		t.Fatal("chmod followed the symlink")
	}
	if err := writeKey(root, "sk-new"); err == nil {
		t.Fatal("write followed the symlink")
	}
	_, err := SaveSettings(root, SaveRequest{
		DisplayName: "N", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI,
		KeyOp: KeyReplace, Key: "sk-new",
	})
	api, ok := err.(*Error)
	if !ok || api.Status != 500 {
		t.Fatalf("save: %#v", err)
	}
	if _, err := LoadSettings(root); err == nil {
		t.Fatal("load followed the symlink")
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("target changed: %q", got)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
	gotLink, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if gotLink != target {
		t.Fatalf("symlink now %s", gotLink)
	}
	if _, err := os.Lstat(filepath.Join(dir, "llm.toml")); !os.IsNotExist(err) {
		t.Fatal("toml written through the symlink setup")
	}
}

func TestEscapingMinoSymlinkIsRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "keep")
	if err := os.WriteFile(sentinel, []byte("stay"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".mino")); err != nil {
		t.Fatal(err)
	}
	_, err := LoadSettings(root)
	api, ok := err.(*Error)
	if !ok || api.Status != 500 || api.Message != "无法读取模型配置" {
		t.Fatalf("load: %#v", err)
	}
	_, err = SaveSettings(root, SaveRequest{
		DisplayName: "N", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI,
		KeyOp: KeyReplace, Key: "sk-new",
	})
	api, ok = err.(*Error)
	if !ok || api.Status != 500 {
		t.Fatalf("save: %#v", err)
	}
	got, err := os.ReadFile(sentinel)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "stay" {
		t.Fatalf("sentinel changed: %q", got)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "keep" {
		t.Fatalf("wrote outside the workspace: %v", entries)
	}
}

func TestInternalMinoSymlinkIsRejected(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "other")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inside, filepath.Join(root, ".mino")); err != nil {
		t.Fatal(err)
	}
	_, err := SaveSettings(root, SaveRequest{
		DisplayName: "N", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI,
		KeyOp: KeyReplace, Key: "sk-new",
	})
	api, ok := err.(*Error)
	if !ok || api.Status != 500 || api.Message != "无法读取模型配置" {
		t.Fatalf("save: %#v", err)
	}
	entries, err := os.ReadDir(inside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("wrote through the symlink: %v", entries)
	}
}

func TestTomlSymlinkIsRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "config")
	const original = "display_name = \"outside\"\n"
	if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".mino")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "llm.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSettings(root); err == nil {
		t.Fatal("load followed the toml symlink")
	}
	_, err := SaveSettings(root, SaveRequest{
		DisplayName: "N", BaseURL: "https://example.com/v1", Protocol: ProtocolOpenAI,
	})
	api, ok := err.(*Error)
	if !ok || api.Status != 500 {
		t.Fatalf("save: %#v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("target changed: %q", got)
	}
	if dest, err := os.Readlink(link); err != nil || dest != target {
		t.Fatalf("symlink now %s (%v)", dest, err)
	}
}
