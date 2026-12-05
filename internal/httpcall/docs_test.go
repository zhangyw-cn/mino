package httpcall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPDocs(t *testing.T) {
	root := repoRoot(t)
	devAPI := readRepoFile(t, root, "docs/dev-api.md")
	for _, path := range []string{
		"POST /api/dev/http/fetch",
		"GET /api/dev/resource/sdk/http.js",
		"已经存在的路径只有这六条",
	} {
		if !strings.Contains(devAPI, path) {
			t.Errorf("docs/dev-api.md missing %s", path)
		}
	}
	if strings.Contains(devAPI, "只有这四条") {
		t.Error("docs/dev-api.md still says four paths")
	}
	httpDoc := readRepoFile(t, root, "docs/http.md")
	for _, text := range []string{
		"/api/dev/resource/sdk/http.js",
		"Mino.http(request, options)",
		"1 MiB",
		"30 秒",
		"请求无效",
		"方法无效",
		"地址无效",
		"响应超过上限",
		"响应不是文本",
		"上游请求失败",
		"上游超时",
		"不跟随重定向",
		"Content-Length",
		"Proxy-Connection",
	} {
		if !strings.Contains(httpDoc, text) {
			t.Errorf("docs/http.md missing %s", text)
		}
	}
	readme := readRepoFile(t, root, "README.md")
	if !strings.Contains(readme, "docs/http.md") {
		t.Error("README.md missing docs/http.md")
	}
	example := readRepoFile(t, root, "example/playground/http.html")
	for _, text := range []string{
		"/api/dev/resource/sdk/http.js",
		"Mino.http",
		"发送",
		"error.message",
		"JSON.stringify",
	} {
		if !strings.Contains(example, text) {
			t.Errorf("example missing %s", text)
		}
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
