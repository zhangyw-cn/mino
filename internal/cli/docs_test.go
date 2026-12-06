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
		".mino/run/mino.log", "one process per workspace", "--port", "no longer accepted",
		"stays behind after", "not tested end to end",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README missing %q", want)
		}
	}
	if strings.Contains(text, "mino [dir] [--port N]") {
		t.Error("README still documents the removed `mino [dir]` form")
	}
}

func TestDocsUseTheSubcommandForm(t *testing.T) {
	for _, path := range []string{
		filepath.Join("..", "..", "web", "README.md"),
		filepath.Join("..", "..", "example", "docs", "sample.md"),
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "cmd/mino serve") {
			t.Errorf("%s does not use `mino serve`", path)
		}
		if strings.Contains(string(b), "cmd/mino ./") {
			t.Errorf("%s still shows the removed `cmd/mino ./...` form", path)
		}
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

func TestSearchDocsDescribeTheIndex(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "search.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"GET /api/fulltext", "fulltext_index", "fulltext_max_file_bytes",
		"fulltext_max_total_bytes", "ranges", "Ctrl", "bigram",
		"中文输入法组字过程中不查询",
		"所在目录为辅", "L 形线",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("docs/search.md missing %q", want)
		}
	}
}

func TestReadmeDocumentsTheSearchView(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"Ctrl/Cmd+Shift+F", "全文搜索", "docs/search.md",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README missing %q", want)
		}
	}
}
