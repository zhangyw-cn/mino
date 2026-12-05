package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/config"
)

func TestLoadCreatesDefaultConfig(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("host: got %q", cfg.Host)
	}
	if cfg.Port != 0 {
		t.Fatalf("port: got %d", cfg.Port)
	}
	if cfg.Name != filepath.Base(root) {
		t.Fatalf("name: got %q want %q", cfg.Name, filepath.Base(root))
	}
	path := filepath.Join(root, ".mino", "config.toml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected config file: %v", err)
	}

	// The written file must round-trip: a second Load reads it instead of
	// recreating defaults, so the fields have to survive on disk.
	reloaded, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Name != cfg.Name || reloaded.Port != cfg.Port || reloaded.Host != cfg.Host {
		t.Fatalf("reloaded = %+v, want %+v", reloaded, cfg)
	}
	if len(reloaded.Ignore) != 0 {
		t.Fatalf("reloaded ignore = %v, want empty", reloaded.Ignore)
	}
}

func TestLoadReadsExistingConfig(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "name = \"demo\"\nport = 7529\nhost = \"127.0.0.1\"\nignore = [\"tmp/**\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "demo" || cfg.Port != 7529 || len(cfg.Ignore) != 1 || cfg.Ignore[0] != "tmp/**" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
}

func TestLoadCorruptConfigFails(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("port = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(root)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadPreviewWidth(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PreviewWidth != "wide" {
		t.Fatalf("default preview width: got %q", cfg.PreviewWidth)
	}
	path := filepath.Join(root, ".mino", "config.toml")
	created, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(created), `preview_width = "wide"`) {
		t.Fatalf("created file missing preview_width: %s", created)
	}

	narrow := "name = \"demo\"\nport = 1\nhost = \"127.0.0.1\"\npreview_width = \"narrow\"\n"
	if err := os.WriteFile(path, []byte(narrow), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PreviewWidth != "wide" {
		t.Fatalf("invalid preview width: got %q", cfg.PreviewWidth)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != narrow {
		t.Fatalf("Load rewrote an invalid preview width:\n%s", after)
	}

	missing := "name = \"demo\"\nport = 1\nhost = \"127.0.0.1\"\n"
	if err := os.WriteFile(path, []byte(missing), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PreviewWidth != "wide" {
		t.Fatalf("missing preview width: got %q", cfg.PreviewWidth)
	}
	after, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != missing {
		t.Fatalf("Load rewrote a file that omitted preview_width:\n%s", after)
	}
}

func TestApplyUpdatesOnlyGivenFields(t *testing.T) {
	root := writeConfig(t, "name = \"demo\"\nport = 9\nhost = \"127.0.0.1\"\nignore = [\"keep/**\"]\npreview_width = \"full\"\n# note\nextra = 1\n")
	path := filepath.Join(root, ".mino", "config.toml")
	width := "standard"
	cfg, err := config.Apply(root, config.Patch{PreviewWidth: &width})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PreviewWidth != "standard" || cfg.Name != "demo" || cfg.Port != 9 || cfg.Host != "127.0.0.1" || len(cfg.Ignore) != 1 || cfg.Ignore[0] != "keep/**" {
		t.Fatalf("width patch clobbered fields: %+v", cfg)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, "note") || strings.Contains(text, "extra") {
		t.Fatalf("rewrite kept a comment or unknown key:\n%s", text)
	}

	ignore := []string{"  tmp/**  ", "", "  "}
	cfg, err = config.Apply(root, config.Patch{Ignore: &ignore})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PreviewWidth != "standard" || len(cfg.Ignore) != 1 || cfg.Ignore[0] != "tmp/**" {
		t.Fatalf("ignore patch: %+v", cfg)
	}

	empty := []string{"", "  "}
	cfg, err = config.Apply(root, config.Patch{Ignore: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Ignore) != 0 {
		t.Fatalf("empty ignore: %+v", cfg.Ignore)
	}
	reloaded, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Ignore) != 0 || reloaded.PreviewWidth != "standard" {
		t.Fatalf("reload after empty ignore: %+v", reloaded)
	}
}

func TestApplyRejectsInvalidFieldsWithoutWriting(t *testing.T) {
	original := "name = \"demo\"\nport = 9\nhost = \"127.0.0.1\"\npreview_width = \"narrow\"\n"
	root := writeConfig(t, original)
	path := filepath.Join(root, ".mino", "config.toml")

	blank := "   "
	port := 65536
	badHost := "  "
	badWidth := "narrow"
	badIgnore := []string{"ok", "a["}
	cases := []struct {
		patch config.Patch
		want  string
	}{
		{config.Patch{Name: &blank}, "名称不能为空"},
		{config.Patch{Port: &port}, "端口须为 0 到 65535 的整数"},
		{config.Patch{Host: &badHost}, "监听地址不能为空"},
		{config.Patch{PreviewWidth: &badWidth}, "预览宽度无效"},
		{config.Patch{Ignore: &badIgnore}, "第 2 条不是合法的 glob：a["},
		{config.Patch{}, "没有要保存的字段"},
	}
	for _, tc := range cases {
		_, err := config.Apply(root, tc.patch)
		var got *config.Error
		if !errors.As(err, &got) || got.Status != 400 || got.Message != tc.want {
			t.Fatalf("patch %+v: got %v, want 400 %s", tc.patch, err, tc.want)
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(body) != original {
			t.Fatalf("failed apply rewrote the file:\n%s", body)
		}
	}

	name := "  renamed  "
	host := " 127.0.0.1 "
	zero := 0
	cfg, err := config.Apply(root, config.Patch{Name: &name, Host: &host, Port: &zero})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "renamed" || cfg.Host != "127.0.0.1" || cfg.Port != 0 || cfg.PreviewWidth != "wide" {
		t.Fatalf("workspace patch: %+v", cfg)
	}
}

func TestMissingFileCreateCannotPassAPatch(t *testing.T) {
	root := t.TempDir()
	name := "kept"
	inGap := make(chan struct{})
	release := make(chan struct{})
	locked := make(chan struct{})
	config.SetLoadGap(func() {
		close(inGap)
		<-release
	})
	config.SetApplyLocked(func() {
		close(locked)
	})
	t.Cleanup(func() {
		config.SetLoadGap(nil)
		config.SetApplyLocked(nil)
	})

	loadErr := make(chan error, 1)
	go func() {
		_, err := config.Load(root)
		loadErr <- err
	}()
	<-inGap

	applyErr := make(chan error, 1)
	go func() {
		_, err := config.Apply(root, config.Patch{Name: &name})
		applyErr <- err
	}()
	select {
	case <-locked:
		t.Fatal("Apply entered the critical section while Load was still creating the file")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)

	if err := <-loadErr; err != nil {
		t.Fatal(err)
	}
	if err := <-applyErr; err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "kept" {
		t.Fatalf("missing-file create overwrote the patch, name %q", cfg.Name)
	}
}

func TestApplyDoesNotReplaceUnreadableFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	original := []byte("port = [\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	width := "full"
	_, err := config.Apply(root, config.Patch{PreviewWidth: &width})
	var got *config.Error
	if !errors.As(err, &got) || got.Status != 500 || got.Message != "无法读取配置" {
		t.Fatalf("got %v", err)
	}
	body, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(body) != string(original) {
		t.Fatalf("unreadable file was replaced:\n%s", body)
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFulltextDefaults(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FulltextIndex {
		t.Fatal("fulltext_index must default to false")
	}
	if cfg.FulltextMaxFileBytes != config.DefaultFulltextMaxFileBytes {
		t.Fatalf("max file bytes = %d", cfg.FulltextMaxFileBytes)
	}
	if cfg.FulltextMaxTotalBytes != config.DefaultFulltextMaxTotalBytes {
		t.Fatalf("max total bytes = %d", cfg.FulltextMaxTotalBytes)
	}
	path := filepath.Join(root, ".mino", "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"fulltext_index", "fulltext_max_file_bytes", "fulltext_max_total_bytes"} {
		if !strings.Contains(string(data), key) {
			t.Errorf("default config.toml missing %q", key)
		}
	}
}

func TestFulltextPatchAndValidation(t *testing.T) {
	root := t.TempDir()
	if _, err := config.Load(root); err != nil {
		t.Fatal(err)
	}
	on := true
	cfg, err := config.Apply(root, config.Patch{FulltextIndex: &on})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.FulltextIndex {
		t.Fatal("fulltext_index not applied")
	}
	// Unrelated fields keep their values.
	if cfg.Host != "127.0.0.1" || cfg.PreviewWidth != "wide" {
		t.Fatalf("cfg = %+v", cfg)
	}

	tooSmall := int64(1024)
	if _, err := config.Apply(root, config.Patch{FulltextMaxFileBytes: &tooSmall}); err == nil {
		t.Fatal("expected a validation error")
	} else if !strings.Contains(err.Error(), "65536") {
		t.Fatalf("error = %v", err)
	}

	tooBig := int64(1 << 40)
	if _, err := config.Apply(root, config.Patch{FulltextMaxTotalBytes: &tooBig}); err == nil {
		t.Fatal("expected a validation error")
	} else if !strings.Contains(err.Error(), "1048576") {
		t.Fatalf("error = %v", err)
	}
}

func TestFulltextOnlyPatchIsNotAnEmptyPatch(t *testing.T) {
	root := t.TempDir()
	if _, err := config.Load(root); err != nil {
		t.Fatal(err)
	}
	off := false
	if _, err := config.Apply(root, config.Patch{FulltextIndex: &off}); err != nil {
		t.Fatalf("fulltext-only patch rejected: %v", err)
	}
}

// A config written before the fulltext keys existed decodes them as zero. The
// zero values are out of range, so load has to fall back to the defaults or
// every old workspace would silently get a 0-byte index cap.
func TestLoadFallsBackForLegacyConfig(t *testing.T) {
	legacy := "name = \"demo\"\nport = 7529\nhost = \"127.0.0.1\"\nignore = [\"tmp/**\"]\n"
	root := writeConfig(t, legacy)
	path := filepath.Join(root, ".mino", "config.toml")

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FulltextIndex {
		t.Fatal("fulltext_index must stay false without the key")
	}
	if cfg.FulltextMaxFileBytes != config.DefaultFulltextMaxFileBytes {
		t.Fatalf("max file bytes = %d, want %d", cfg.FulltextMaxFileBytes, config.DefaultFulltextMaxFileBytes)
	}
	if cfg.FulltextMaxTotalBytes != config.DefaultFulltextMaxTotalBytes {
		t.Fatalf("max total bytes = %d, want %d", cfg.FulltextMaxTotalBytes, config.DefaultFulltextMaxTotalBytes)
	}

	// load corrects in memory but must not rewrite the file.
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != legacy {
		t.Fatalf("Load rewrote a legacy config:\n%s", after)
	}
	if strings.Contains(string(after), "fulltext_") {
		t.Fatalf("Load added fulltext keys to the file:\n%s", after)
	}
}

func TestLoadFallsBackForOutOfRangeFulltextValues(t *testing.T) {
	original := "name = \"demo\"\nport = 7529\nhost = \"127.0.0.1\"\n" +
		"fulltext_index = true\nfulltext_max_file_bytes = 5\nfulltext_max_total_bytes = 999999999999\n"
	root := writeConfig(t, original)
	path := filepath.Join(root, ".mino", "config.toml")

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.FulltextIndex {
		t.Fatal("fulltext_index = true must survive a bad byte limit")
	}
	if cfg.FulltextMaxFileBytes != config.DefaultFulltextMaxFileBytes {
		t.Fatalf("max file bytes = %d, want %d", cfg.FulltextMaxFileBytes, config.DefaultFulltextMaxFileBytes)
	}
	if cfg.FulltextMaxTotalBytes != config.DefaultFulltextMaxTotalBytes {
		t.Fatalf("max total bytes = %d, want %d", cfg.FulltextMaxTotalBytes, config.DefaultFulltextMaxTotalBytes)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != original {
		t.Fatalf("Load rewrote an out-of-range config:\n%s", after)
	}
}
