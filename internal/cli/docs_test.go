package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadmeDocumentsSubcommands(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"mino serve", "mino start", "mino stop", "mino status",
		".mino/run/mino.log", "one process per workspace", "--port",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README missing %q", want)
		}
	}
	if strings.Contains(text, "mino [dir] [--port N]") {
		t.Error("README still documents the removed `mino [dir]` form")
	}
}

func TestConfigDocsExplainPortFlag(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "config.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{"--port", "`serve`", "`start`"} {
		if !strings.Contains(text, want) {
			t.Errorf("docs/config.md missing %q", want)
		}
	}
}
