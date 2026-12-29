package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/config"
)

func TestLoadIconSection(t *testing.T) {
	root := writeConfig(t, "name = \"demo\"\n[icon]\ncolor = \"indigo\"\nglyph = \"terminal-window\"\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Icon == nil || cfg.Icon.Color != "indigo" || cfg.Icon.Glyph != "terminal-window" {
		t.Fatalf("icon = %+v", cfg.Icon)
	}

	bad := "name = \"demo\"\n[icon]\ncolor = \"indigo\"\nglyph = \"terminal-window\"\ntext = \"M\"\n"
	if err := os.WriteFile(filepath.Join(root, ".mino", "config.toml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Icon != nil {
		t.Fatalf("invalid icon must fall back: %+v", cfg.Icon)
	}
	after, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if string(after) != bad {
		t.Fatal("Load rewrote an invalid icon section")
	}
}

func TestApplyIcon(t *testing.T) {
	root := t.TempDir()
	glyph := config.IconPatch{Mode: "custom", Color: "indigo", Glyph: "terminal-window"}
	cfg, err := config.Apply(root, config.Patch{Icon: &glyph})
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Icon; got == nil || got.Glyph != "terminal-window" || got.Color != "indigo" {
		t.Fatalf("icon = %+v", got)
	}
	body, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if !strings.Contains(string(body), "[icon]") || !strings.Contains(string(body), `glyph = "terminal-window"`) {
		t.Fatalf("config = %s", body)
	}
	reloaded, err := config.Load(root)
	if err != nil || reloaded.Icon == nil || *reloaded.Icon != *cfg.Icon {
		t.Fatalf("roundtrip: %+v %v", reloaded.Icon, err)
	}
	auto := config.IconPatch{Mode: "auto"}
	cfg, err = config.Apply(root, config.Patch{Icon: &auto})
	if err != nil || cfg.Icon != nil {
		t.Fatalf("auto: %+v %v", cfg.Icon, err)
	}
	body, _ = os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if strings.Contains(string(body), "[icon]") {
		t.Fatalf("auto still writes icon table: %s", body)
	}
}

func TestApplyRejectsBadIcon(t *testing.T) {
	root := writeConfig(t, "name = \"demo\"\n")
	original, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	for _, tc := range []struct {
		patch config.IconPatch
		want  string
	}{
		{config.IconPatch{Mode: "nope"}, "图标模式无效"},
		{config.IconPatch{Mode: "custom", Color: "nope", Glyph: "terminal-window"}, "图标颜色无效"},
		{config.IconPatch{Mode: "custom", Color: "indigo", Glyph: "nope"}, "图标图形无效"},
		{config.IconPatch{Mode: "custom", Color: "indigo", Text: "A<"}, "图标文字须为 1–2 个字母或数字"},
		{config.IconPatch{Mode: "custom", Color: "indigo"}, "图标标记须为图形或文字之一"},
		{config.IconPatch{Mode: "custom", Color: "indigo", Glyph: "terminal-window", Text: "M"}, "图标标记须为图形或文字之一"},
		{config.IconPatch{Mode: "custom", Glyph: "terminal-window"}, "图标颜色无效"},
	} {
		var iconPatch config.IconPatch = tc.patch
		_, err := config.Apply(root, config.Patch{Icon: &iconPatch})
		var got *config.Error
		if !errors.As(err, &got) || got.Status != 400 || got.Message != tc.want {
			t.Fatalf("%+v: got %v want %q", tc.patch, err, tc.want)
		}
		after, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
		if string(after) != string(original) {
			t.Fatal("failed apply rewrote config")
		}
	}
}

func TestLoadIconFallbackAndText(t *testing.T) {
	for _, body := range []string{
		"name = \"demo\"\n[icon]\ncolor = \"nope\"\nglyph = \"terminal-window\"\n",
		"name = \"demo\"\n[icon]\ncolor = \"indigo\"\nglyph = \"nope\"\n",
		"name = \"demo\"\n[icon]\ncolor = \"indigo\"\ntext = \"A<\"\n",
		"name = \"demo\"\n[icon]\ncolor = \"indigo\"\n",
	} {
		root := writeConfig(t, body)
		path := filepath.Join(root, ".mino", "config.toml")
		cfg, err := config.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Icon != nil {
			t.Fatalf("invalid icon must fall back: %q -> %+v", body, cfg.Icon)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != body {
			t.Fatalf("Load rewrote an invalid icon section %q", body)
		}
	}

	root := writeConfig(t, "name = \"demo\"\n[icon]\ncolor = \"indigo\"\ntext = \"M\"\n")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Icon == nil || cfg.Icon.Color != "indigo" || cfg.Icon.Text != "M" || cfg.Icon.Glyph != "" {
		t.Fatalf("icon = %+v", cfg.Icon)
	}

	plain := writeConfig(t, "name = \"demo\"\n")
	cfg, err = config.Load(plain)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Icon != nil {
		t.Fatalf("absent icon must be nil: %+v", cfg.Icon)
	}
}

func TestApplyIconTextAndPreservesOtherFields(t *testing.T) {
	root := writeConfig(t, "name = \"demo\"\nport = 9\nhost = \"127.0.0.1\"\n")
	text := config.IconPatch{Mode: "custom", Color: "rose", Text: "AB"}
	cfg, err := config.Apply(root, config.Patch{Icon: &text})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Icon == nil || cfg.Icon.Color != "rose" || cfg.Icon.Text != "AB" || cfg.Icon.Glyph != "" {
		t.Fatalf("icon = %+v", cfg.Icon)
	}
	if cfg.Name != "demo" || cfg.Port != 9 {
		t.Fatalf("icon patch clobbered fields: %+v", cfg)
	}
	body, err := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `text = "AB"`) || strings.Contains(string(body), "glyph =") {
		t.Fatalf("config = %s", body)
	}
}
