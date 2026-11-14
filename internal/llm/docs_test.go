package llm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevDocs(t *testing.T) {
	root := repoRoot(t)
	devAPI := readRepoFile(t, root, "docs/dev-api.md")
	for _, path := range []string{
		"POST /api/dev/llm/chat",
		"GET /api/dev/llm/settings",
		"PUT /api/dev/llm/settings",
		"GET /api/dev/resource/sdk/llm.js",
	} {
		if !strings.Contains(devAPI, path) {
			t.Errorf("docs/dev-api.md missing %s", path)
		}
	}
	llmDoc := readRepoFile(t, root, "docs/llm.md")
	if !strings.Contains(llmDoc, "/api/dev/resource/sdk/llm.js") {
		t.Error("docs/llm.md missing /api/dev/resource/sdk/llm.js")
	}
	example := readRepoFile(t, root, "example/playground/chat.html")
	if !strings.Contains(example, "/api/dev/resource/sdk/llm.js") {
		t.Error("example/playground/chat.html missing /api/dev/resource/sdk/llm.js")
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func readRepoFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}
