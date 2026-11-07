# Settings Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an Explorer settings form that edits Markdown preview width and `.mino/config.toml`, and stop storing preview width in `localStorage`.

**Architecture:** `internal/config` loads, validates, and atomically rewrites the known config fields. `GET` and `PATCH /api/config` expose that file. The workbench keeps one in-memory preview width and one workspace snapshot; the status bar and the settings radios both call the same width updater, which posts `md-preview-width` and PATCHes only `previewWidth`. Workspace save PATCHes only name, port, host, and ignore.

**Tech Stack:** Go 1.24, `github.com/BurntSushi/toml`, `github.com/bmatcuk/doublestar/v4`, React 19, TypeScript, Vitest, Testing Library.

**Spec:** `docs/superpowers/specs/2026-11-07-mino-settings-panel-design.md` (approved 2026-11-07).

## Global Constraints

- Preview width values are `standard`, `wide`, and `full`. Labels are 标宽, 较宽, and 全宽. Missing or unrecognized stored values read as `wide`.
- TOML field is `preview_width`. JSON field is `previewWidth`.
- `GET /api/config` and `PATCH /api/config` read and write the file. They do not report or change this process's listen address. `--port` still overrides the listen port for this run only.
- A preview-width change sends `{ "previewWidth" }` only. Workspace save sends `{ "name", "port", "host", "ignore" }` and omits `previewWidth`.
- Validation errors are HTTP 400 `{"error":"<message>"}` with these exact messages: 名称不能为空, 端口须为 0 到 65535 的整数, 监听地址不能为空, 第 N 条不是合法的 glob：`<pattern>`, 预览宽度无效. `N` is the 1-based index after blank lines are removed.
- A body with no recognized fields returns 400 `{"error":"没有要保存的字段"}`. Malformed JSON returns 400 `{"error":"请求无效"}`. Unknown JSON fields are ignored.
- An unparseable file returns 500 `{"error":"无法读取配置"}` and is not rewritten. A failed write returns 500 `{"error":"无法写入配置"}` and does not replace the file. A missing file is created from defaults.
- Any successful write rewrites the whole file from the known fields. Comments and unknown keys are dropped.
- Writes are serialized. Write a temp file in `.mino`, then rename it over `config.toml`.
- The command-center title still comes from startup `/api/meta`. Saving does not change it.
- The workbench and Markdown viewer do not read or write `localStorage` for preview width. `sessionStorage` key `mino-open-path` stays. Example HTML `localStorage` stays.
- Do not persist sidebar collapse, outline collapse, or Quick Open recents.
- Do not hot-reload name, port, host, or ignore, and do not add a restart button.
- UI copy stays the Chinese strings in the spec. No raw hex or `rgb(` / `hsl(` in `web/src` components. Do not set `data-theme`.
- Built-in ignore patterns are not shown or edited.

## File structure

- `internal/config/config.go` — load, normalize, validate, and save `.mino/config.toml`. One mutex around apply.
- `internal/config/config_test.go` — file behavior, including bytes left unchanged on failure.
- `internal/server/server.go` — `GET` and `PATCH /api/config` only. No catalog or listen-port changes.
- `internal/server/server_test.go` — HTTP status, JSON errors, and file-port vs listen-port.
- `web/src/lib/preview-width.ts` — parse, apply, and postMessage only.
- `web/src/lib/api.ts` — `fetchConfig` and `patchConfig`.
- `web/src/features/settings/SettingsPane.tsx` — the form. Draft state lives here.
- `web/src/app/WorkbenchApp.tsx` — snapshot, width updates, sidebar swap.
- `web/src/features/status-bar/StatusBar.tsx` — menu calls the parent and still posts to the iframe.
- `web/src/md/MarkdownViewer.tsx` — boot at `wide`.
- `README.md` — config field, settings entry, removal of `mino-md-preview-width`.

---

### Task 1: Read `preview_width`

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Consumes: existing `config.Load(root string) (Config, error)`
- Produces: `Config.PreviewWidth string` with toml tag `preview_width`. `Load` returns `wide` when the key is missing or not `standard`, `wide`, or `full`. `Load` does not rewrite an existing file to add or fix that key.

- [ ] **Step 1: Write the failing test**

Append to `internal/config/config_test.go`:

```go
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
```

Add `"strings"` to the test imports.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/config/ -count=1 -run TestLoadPreviewWidth`

Expected: FAIL because `Config` has no `PreviewWidth` field.

- [ ] **Step 3: Write the minimal implementation**

In `internal/config/config.go`, add the field and the default:

```go
type Config struct {
	Name         string   `toml:"name"`
	Port         int      `toml:"port"`
	Host         string   `toml:"host"`
	Ignore       []string `toml:"ignore"`
	PreviewWidth string   `toml:"preview_width"`
}

func defaultConfig(root string) Config {
	return Config{
		Name:         filepath.Base(root),
		Port:         0,
		Host:         "127.0.0.1",
		Ignore:       nil,
		PreviewWidth: "wide",
	}
}
```

After the existing empty-name fallback in `Load`, normalize without writing:

```go
switch cfg.PreviewWidth {
case "standard", "wide", "full":
default:
	cfg.PreviewWidth = "wide"
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/config/ -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "$(cat <<'EOF'
feat(config): read preview_width from the workspace file

Missing and unrecognized values load as wide without rewriting the file.

EOF
)"
```

---

### Task 2: Validate and save a config patch

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Consumes: `Load` and `Config.PreviewWidth` from Task 1
- Produces:
  - `type Patch struct { Name *string; Port *int; Host *string; Ignore *[]string; PreviewWidth *string }`
  - `type Error struct { Status int; Message string }` with `Error() string`
  - `func Apply(root string, patch Patch) (Config, error)`
  - `Apply` locks a package mutex for the whole read-modify-write. It saves by writing a temp file in `.mino` and renaming it over `config.toml`.
  - An empty patch returns `&Error{Status: 400, Message: "没有要保存的字段"}`.
  - Read failure returns status 500 and 无法读取配置. Write failure returns status 500 and 无法写入配置.

- [ ] **Step 1: Write the failing test**

Append to `internal/config/config_test.go`:

```go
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
```

Add `"errors"` to the test imports.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/config/ -count=1 -run 'TestApply'`

Expected: FAIL because `config.Apply` is undefined.

- [ ] **Step 3: Write the minimal implementation**

Add these imports in `internal/config/config.go`: `"strings"`, `"sync"`, and `"github.com/bmatcuk/doublestar/v4"`.

Add this below the `Config` struct:

```go
type Patch struct {
	Name         *string
	Port         *int
	Host         *string
	Ignore       *[]string
	PreviewWidth *string
}

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func fieldError(message string) error {
	return &Error{Status: 400, Message: message}
}

var applyMu sync.Mutex

func Apply(root string, patch Patch) (Config, error) {
	applyMu.Lock()
	defer applyMu.Unlock()

	if patch.Name == nil && patch.Port == nil && patch.Host == nil && patch.Ignore == nil && patch.PreviewWidth == nil {
		return Config{}, fieldError("没有要保存的字段")
	}
	cfg, err := Load(root)
	if err != nil {
		return Config{}, &Error{Status: 500, Message: "无法读取配置"}
	}
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return Config{}, fieldError("名称不能为空")
		}
		cfg.Name = name
	}
	if patch.Port != nil {
		if *patch.Port < 0 || *patch.Port > 65535 {
			return Config{}, fieldError("端口须为 0 到 65535 的整数")
		}
		cfg.Port = *patch.Port
	}
	if patch.Host != nil {
		host := strings.TrimSpace(*patch.Host)
		if host == "" {
			return Config{}, fieldError("监听地址不能为空")
		}
		cfg.Host = host
	}
	if patch.Ignore != nil {
		cleaned := make([]string, 0, len(*patch.Ignore))
		for _, line := range *patch.Ignore {
			pattern := strings.TrimSpace(line)
			if pattern == "" {
				continue
			}
			if !doublestar.ValidatePattern(pattern) {
				return Config{}, fieldError(fmt.Sprintf("第 %d 条不是合法的 glob：%s", len(cleaned)+1, pattern))
			}
			cleaned = append(cleaned, pattern)
		}
		cfg.Ignore = cleaned
	}
	if patch.PreviewWidth != nil {
		switch *patch.PreviewWidth {
		case "standard", "wide", "full":
			cfg.PreviewWidth = *patch.PreviewWidth
		default:
			return Config{}, fieldError("预览宽度无效")
		}
	}
	if err := save(root, cfg); err != nil {
		return Config{}, &Error{Status: 500, Message: "无法写入配置"}
	}
	return cfg, nil
}

func save(root string, cfg Config) error {
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	final := filepath.Join(dir, "config.toml")
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
```

Change the create branch of `Load` so it uses `save` instead of its own encoder and `os.WriteFile`. Keep the `MkdirAll` that already runs before the write, or let `save` create the directory. After the change, a missing file still returns `defaultConfig(root)`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/config/ -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "$(cat <<'EOF'
feat(config): patch and rewrite the workspace file

Partial updates validate before an atomic rewrite, and a failed apply leaves the file bytes alone.

EOF
)"
```

---

### Task 3: Serve `GET` and `PATCH /api/config`

**Files:**
- Modify: `internal/server/server.go`
- Test: `internal/server/server_test.go`

**Interfaces:**
- Consumes: `config.Load`, `config.Apply`, `config.Patch`, `config.Error` from Tasks 1 and 2. `Server.root` is the workspace root.
- Produces: `GET /api/config` and `PATCH /api/config`. JSON keys are `name`, `port`, `host`, `ignore`, `previewWidth`. `ignore` is a JSON array, never null. The handler does not read `cfgName` or the listen port.

- [ ] **Step 1: Write the failing test**

Append to `internal/server/server_test.go`:

```go
func TestConfigGetReturnsFilePort(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()

	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	listenPort := ts.Listener.Addr().(*net.TCPAddr).Port
	filePort := 7529
	if filePort == listenPort {
		filePort = 7530
	}
	content := []byte(fmt.Sprintf("name = \"demo\"\nport = %d\nhost = \"127.0.0.1\"\nignore = [\"tmp/**\"]\npreview_width = \"full\"\n", filePort))
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Name         string   `json:"name"`
		Port         int      `json:"port"`
		Host         string   `json:"host"`
		Ignore       []string `json:"ignore"`
		PreviewWidth string   `json:"previewWidth"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status)
	}
	if body.Name != "demo" || body.Port != filePort || body.Host != "127.0.0.1" || body.PreviewWidth != "full" || len(body.Ignore) != 1 || body.Ignore[0] != "tmp/**" {
		t.Fatalf("config: %+v", body)
	}
}

func TestConfigPatchAndErrors(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()
	path := filepath.Join(root, ".mino", "config.toml")

	res, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("missing file was not created: %v", err)
	}

	req, err := http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader(`{"previewWidth":"full","unknown":true}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var patched struct {
		Name         string `json:"name"`
		PreviewWidth string `json:"previewWidth"`
	}
	if err := json.NewDecoder(res.Body).Decode(&patched); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || patched.PreviewWidth != "full" || patched.Name == "" {
		t.Fatalf("width patch: status %d body %+v", res.StatusCode, patched)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	req, err = http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader(`{"name":"   "}`))
	if err != nil {
		t.Fatal(err)
	}
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var failure struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest || failure.Error != "名称不能为空" {
		t.Fatalf("blank name: %d %q", res.StatusCode, failure.Error)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("invalid patch rewrote the file")
	}

	req, err = http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader("{"))
	if err != nil {
		t.Fatal(err)
	}
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest || failure.Error != "请求无效" {
		t.Fatalf("malformed json: %d %q", res.StatusCode, failure.Error)
	}

	if err := os.WriteFile(path, []byte("port = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusInternalServerError || failure.Error != "无法读取配置" {
		t.Fatalf("unreadable get: %d %q", res.StatusCode, failure.Error)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "port = [\n" {
		t.Fatalf("unreadable file changed: %s", body)
	}
}
```

Add `"fmt"` and `"net"` to the server test imports.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/server/ -count=1 -run 'TestConfig'`

Expected: FAIL with 404, because the routes are not registered.

- [ ] **Step 3: Write the minimal implementation**

In `internal/server/server.go`, import `github.com/zhangyw-cn/mino/internal/config`.

Register both routes in `Handler` next to `/api/meta`:

```go
mux.HandleFunc("GET /api/config", s.getConfig)
mux.HandleFunc("PATCH /api/config", s.patchConfig)
```

Add the handlers:

```go
type configJSON struct {
	Name         string   `json:"name"`
	Port         int      `json:"port"`
	Host         string   `json:"host"`
	Ignore       []string `json:"ignore"`
	PreviewWidth string   `json:"previewWidth"`
}

func configBody(cfg config.Config) configJSON {
	ignore := cfg.Ignore
	if ignore == nil {
		ignore = []string{}
	}
	return configJSON{
		Name:         cfg.Name,
		Port:         cfg.Port,
		Host:         cfg.Host,
		Ignore:       ignore,
		PreviewWidth: cfg.PreviewWidth,
	}
}

func writeConfigError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: message})
}

func (s *Server) getConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := config.Load(s.root)
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法读取配置")
		return
	}
	writeJSON(w, configBody(cfg))
}

func (s *Server) patchConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name         *string   `json:"name"`
		Port         *int      `json:"port"`
		Host         *string   `json:"host"`
		Ignore       *[]string `json:"ignore"`
		PreviewWidth *string   `json:"previewWidth"`
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		if errors.Is(err, io.EOF) {
			writeConfigError(w, http.StatusBadRequest, "没有要保存的字段")
			return
		}
		writeConfigError(w, http.StatusBadRequest, "请求无效")
		return
	}
	cfg, err := config.Apply(s.root, config.Patch{
		Name:         body.Name,
		Port:         body.Port,
		Host:         body.Host,
		Ignore:       body.Ignore,
		PreviewWidth: body.PreviewWidth,
	})
	if err != nil {
		var cerr *config.Error
		if errors.As(err, &cerr) {
			writeConfigError(w, cerr.Status, cerr.Message)
			return
		}
		writeConfigError(w, http.StatusInternalServerError, "无法读取配置")
		return
	}
	writeJSON(w, configBody(cfg))
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/server/ -count=1 -run 'TestConfig'`

Expected: PASS

Then run: `go test ./internal/config/ ./internal/server/ -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/server/server.go internal/server/server_test.go
git commit -m "$(cat <<'EOF'
feat(server): read and patch workspace config over HTTP

The config routes return the file port and leave an unreadable config file untouched.

EOF
)"
```

---

### Task 4: Call the config API from the web client

**Files:**
- Modify: `web/src/lib/api.ts`
- Test: `web/src/lib/api.test.ts`

**Interfaces:**
- Consumes: the JSON shape from Task 3
- Produces:

```ts
export type WorkspaceConfig = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
  previewWidth: PreviewWidth;
};

export function fetchConfig(signal?: AbortSignal): Promise<WorkspaceConfig>;
export function patchConfig(
  body: Partial<WorkspaceConfig>,
): Promise<WorkspaceConfig>;
```

`patchConfig` sends only the keys present on `body`. A non-OK response throws `Error` whose message is the JSON `error` string. `fetchConfig` passes `signal` through. `previewWidth` is parsed with `parsePreviewWidth`, so an unexpected string becomes `wide`.

- [ ] **Step 1: Write the failing test**

Append to `web/src/lib/api.test.ts`:

```ts
import { fetchConfig, patchConfig } from "./api";

describe("config api", () => {
  it("reads previewWidth and posts only the keys it was given", async () => {
    const calls: { url: string; method: string; body: string | null }[] = [];
    vi.stubGlobal(
      "fetch",
      (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({
          url: String(input),
          method: init?.method ?? "GET",
          body: typeof init?.body === "string" ? init.body : null,
        });
        const payload =
          (init?.method ?? "GET") === "PATCH"
            ? { name: "demo", port: 9, host: "127.0.0.1", ignore: ["tmp/**"], previewWidth: "full" }
            : { name: "demo", port: 9, host: "127.0.0.1", ignore: [], previewWidth: "nope" };
        return Promise.resolve(
          new Response(JSON.stringify(payload), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          }),
        );
      },
    );

    await expect(fetchConfig()).resolves.toMatchObject({ previewWidth: "wide", ignore: [] });
    await patchConfig({ previewWidth: "full" });
    expect(calls[1]).toMatchObject({
      url: "/api/config",
      method: "PATCH",
      body: JSON.stringify({ previewWidth: "full" }),
    });

    vi.unstubAllGlobals();
  });

  it("throws the server error string", async () => {
    vi.stubGlobal("fetch", () =>
      Promise.resolve(
        new Response(JSON.stringify({ error: "名称不能为空" }), { status: 400 }),
      ),
    );
    await expect(patchConfig({ name: " " })).rejects.toThrow("名称不能为空");
    vi.unstubAllGlobals();
  });
});
```

Add `vi` to the vitest import in that file.

- [ ] **Step 2: Run the test to verify it fails**

Run: `npm test -- src/lib/api.test.ts`

Working directory: `web`

Expected: FAIL because `fetchConfig` is not exported.

- [ ] **Step 3: Write the minimal implementation**

In `web/src/lib/api.ts`, import `parsePreviewWidth` and `PreviewWidth` from `./preview-width`. Add:

```ts
export type WorkspaceConfig = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
  previewWidth: PreviewWidth;
};

type ConfigResponse = {
  name?: string;
  port?: number;
  host?: string;
  ignore?: string[] | null;
  previewWidth?: unknown;
  error?: string;
};

function toWorkspaceConfig(body: ConfigResponse): WorkspaceConfig {
  return {
    name: body.name ?? "",
    port: typeof body.port === "number" ? body.port : 0,
    host: body.host ?? "",
    ignore: Array.isArray(body.ignore) ? body.ignore : [],
    previewWidth: parsePreviewWidth(body.previewWidth),
  };
}

async function configError(response: Response): Promise<Error> {
  try {
    const body = (await response.json()) as ConfigResponse;
    if (body.error) return new Error(body.error);
  } catch {
    /* response had no JSON error */
  }
  return new Error(`HTTP ${response.status}`);
}

export async function fetchConfig(signal?: AbortSignal): Promise<WorkspaceConfig> {
  const response = await fetch("/api/config", { signal });
  if (!response.ok) throw await configError(response);
  return toWorkspaceConfig((await response.json()) as ConfigResponse);
}

export async function patchConfig(
  body: Partial<WorkspaceConfig>,
): Promise<WorkspaceConfig> {
  const response = await fetch("/api/config", {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw await configError(response);
  return toWorkspaceConfig((await response.json()) as ConfigResponse);
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `npm test -- src/lib/api.test.ts`

Working directory: `web`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/api.ts web/src/lib/api.test.ts
git commit -m "$(cat <<'EOF'
feat(web): fetch and patch workspace config

The client sends only the fields it was given and surfaces the server error string.

EOF
)"
```

---

### Task 5: Build the settings form

**Files:**
- Create: `web/src/features/settings/SettingsPane.tsx`
- Test: `web/src/features/settings/SettingsPane.test.tsx`

**Interfaces:**
- Consumes: `PreviewWidth` and `WIDTH_LABELS` from `web/src/lib/preview-width.ts`. `WorkspaceConfig` from Task 4, except this component does not fetch.
- Produces:

```ts
export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
};

export type SettingsPaneProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
  onSave: (body: WorkspaceSave) => Promise<void>;
};

export function SettingsPane(props: SettingsPaneProps): JSX.Element | null;
```

When `workspace` is null and `loadError` is set, render the error and a button named 重试, and render no inputs. When both are empty, render null. Otherwise copy name, port, host, and ignore into local draft state when the `workspace` object identity changes. Preview width is not part of the draft. Port text is trimmed; `08` saves as `8`; `1.5`, `80abc`, and an empty string set the save line to 端口须为 0 到 65535 的整数 and do not call `onSave`. Ignore is split on newlines, trimmed, and blank lines are dropped. The save button is disabled while `onSave` is in flight. The line beside it is `role="status"` and uses the three sentences from the spec.

- [ ] **Step 1: Write the failing test**

Create `web/src/features/settings/SettingsPane.test.tsx`:

```tsx
import { cleanup, render, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { WorkspaceConfig } from "../../lib/api";
import { SettingsPane } from "./SettingsPane";

const workspace: WorkspaceConfig = {
  name: "demo",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "wide",
};

afterEach(() => {
  cleanup();
});

function renderPane(overrides: Partial<Parameters<typeof SettingsPane>[0]> = {}) {
  const onPreviewWidthChange = vi.fn();
  const onRetry = vi.fn();
  const onSave = vi.fn().mockResolvedValue(undefined);
  const view = render(
    <SettingsPane
      previewWidth="wide"
      onPreviewWidthChange={onPreviewWidthChange}
      widthError={null}
      workspace={workspace}
      loadError={null}
      onRetry={onRetry}
      onSave={onSave}
      {...overrides}
    />,
  );
  return { view, onPreviewWidthChange, onRetry, onSave };
}

describe("SettingsPane", () => {
  it("shows a retry and no inputs when config has not loaded", () => {
    const { view, onRetry } = renderPane({
      workspace: null,
      loadError: "无法读取配置",
    });
    expect(view.getByRole("alert")).toHaveTextContent("无法读取配置");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    view.getByRole("button", { name: "重试" }).click();
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("updates width immediately and saves only workspace fields", async () => {
    const user = userEvent.setup();
    const { view, onPreviewWidthChange, onSave } = renderPane();
    await user.click(view.getByRole("radio", { name: "全宽" }));
    expect(onPreviewWidthChange).toHaveBeenCalledWith("full");

    await user.clear(view.getByRole("textbox", { name: "名称" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "renamed");
    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "08");
    await user.clear(view.getByRole("textbox", { name: "ignore" }));
    await user.type(view.getByRole("textbox", { name: "ignore" }), "a/**{Enter}{Enter}  b/**  ");
    await user.click(view.getByRole("button", { name: "保存" }));

    expect(onSave).toHaveBeenCalledWith({
      name: "renamed",
      port: 8,
      host: "127.0.0.1",
      ignore: ["a/**", "b/**"],
    });
    expect(view.getByRole("status")).toHaveTextContent("已保存。重启 mino 后生效。");
  });

  it("keeps an invalid port local and restores the idle sentence after an edit", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn().mockRejectedValue(new Error("监听地址不能为空"));
    const { view } = renderPane({ onSave });

    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "1.5");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSave).not.toHaveBeenCalled();
    expect(view.getByRole("status")).toHaveTextContent("端口须为 0 到 65535 的整数");
    expect(view.getByRole("textbox", { name: "端口" })).toHaveValue("1.5");

    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "9");
    await user.clear(view.getByRole("textbox", { name: "监听地址" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSave).toHaveBeenCalledWith({
      name: "demo",
      port: 9,
      host: "",
      ignore: ["tmp/**"],
    });
    expect(view.getByRole("status")).toHaveTextContent("监听地址不能为空");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");

    await user.type(view.getByRole("textbox", { name: "名称" }), "x");
    expect(view.getByRole("status")).toHaveTextContent(
      "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
    );
  });

  it("shows the host warning and the width error", () => {
    const { view } = renderPane({ widthError: "预览宽度未能写入配置" });
    expect(view.getByText("非本机地址会把工作台暴露到网络上。")).toBeTruthy();
    expect(within(view.container).getByRole("alert")).toHaveTextContent(
      "预览宽度未能写入配置",
    );
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `npm test -- src/features/settings/SettingsPane.test.tsx`

Working directory: `web`

Expected: FAIL because `./SettingsPane` does not exist.

- [ ] **Step 3: Write the minimal implementation**

Create `web/src/features/settings/SettingsPane.tsx`:

```tsx
import { useEffect, useState } from "react";
import type { WorkspaceConfig } from "../../lib/api";
import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];
const IDLE =
  "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。";
const SAVED = "已保存。重启 mino 后生效。";
const PORT_ERROR = "端口须为 0 到 65535 的整数";

export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
};

export type SettingsPaneProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
  onSave: (body: WorkspaceSave) => Promise<void>;
};

export function SettingsPane({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  workspace,
  loadError,
  onRetry,
  onSave,
}: SettingsPaneProps) {
  const [name, setName] = useState("");
  const [port, setPort] = useState("");
  const [host, setHost] = useState("");
  const [ignoreText, setIgnoreText] = useState("");
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState(IDLE);

  useEffect(() => {
    if (!workspace) return;
    setName(workspace.name);
    setPort(String(workspace.port));
    setHost(workspace.host);
    setIgnoreText(workspace.ignore.join("\n"));
  }, [workspace]);

  if (!workspace) {
    if (!loadError) return null;
    return (
      <div className="px-3 py-2 text-ui text-fg">
        <p role="alert">{loadError}</p>
        <button
          type="button"
          className="mino-chrome-button mt-2 h-control rounded-control border border-line px-2"
          onClick={onRetry}
        >
          重试
        </button>
      </div>
    );
  }

  function edit(update: () => void) {
    update();
    setStatus(IDLE);
  }

  async function save() {
    const portText = port.trim();
    if (!/^\d+$/.test(portText) || Number(portText) > 65535) {
      setStatus(PORT_ERROR);
      return;
    }
    const ignore = ignoreText
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line !== "");
    setSaving(true);
    setStatus(IDLE);
    try {
      await onSave({
        name: name.trim(),
        port: Number(portText),
        host: host.trim(),
        ignore,
      });
      setStatus(SAVED);
    } catch (error) {
      setStatus(error instanceof Error ? error.message : "无法写入配置");
    } finally {
      setSaving(false);
    }
  }

  return (
    <form
      className="flex flex-col gap-3 px-3 py-2 text-ui text-fg"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <fieldset className="flex flex-col gap-1">
        <legend className="text-caption text-muted">预览宽度</legend>
        {WIDTHS.map((mode) => (
          <label key={mode} className="flex items-center gap-2">
            <input
              type="radio"
              name="preview-width"
              value={mode}
              checked={previewWidth === mode}
              onChange={() => onPreviewWidthChange(mode)}
            />
            {WIDTH_LABELS[mode]}
          </label>
        ))}
        {widthError ? <p role="alert">{widthError}</p> : null}
      </fieldset>

      <label className="flex flex-col gap-1">
        名称
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={name}
          onChange={(event) => edit(() => setName(event.target.value))}
        />
      </label>
      <label className="flex flex-col gap-1">
        端口
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={port}
          inputMode="numeric"
          onChange={(event) => edit(() => setPort(event.target.value))}
        />
      </label>
      <label className="flex flex-col gap-1">
        监听地址
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={host}
          onChange={(event) => edit(() => setHost(event.target.value))}
        />
        <span className="text-caption text-muted">
          非本机地址会把工作台暴露到网络上。
        </span>
      </label>
      <label className="flex flex-col gap-1">
        ignore
        <textarea
          rows={4}
          className="rounded-control border border-line bg-canvas px-2 py-1"
          value={ignoreText}
          onChange={(event) => edit(() => setIgnoreText(event.target.value))}
        />
      </label>
      <div className="flex flex-col gap-1">
        <button
          type="submit"
          className="mino-chrome-button h-control rounded-control border border-line px-2"
          disabled={saving}
        >
          保存
        </button>
        <p role="status" className="text-caption text-muted">
          {status}
        </p>
      </div>
    </form>
  );
}
```

The accessible name of a wrapped input is its label text. The ignore label text is `ignore`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `npm test -- src/features/settings/SettingsPane.test.tsx src/styles/no-raw-color.test.ts`

Working directory: `web`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsPane.tsx web/src/features/settings/SettingsPane.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): add the explorer settings form

The form keeps a local workspace draft and reports width changes immediately.

EOF
)"
```

---

### Task 6: Wire the sidebar, drop `localStorage`

**Files:**
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/features/status-bar/StatusBar.tsx`
- Modify: `web/src/features/status-bar/StatusBar.test.tsx`
- Modify: `web/src/lib/preview-width.ts`
- Modify: `web/src/lib/preview-width.test.ts`
- Modify: `web/src/md/MarkdownViewer.tsx`
- Modify: `web/src/md/MarkdownViewer.test.tsx`
- Create: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: `fetchConfig`, `patchConfig`, and `WorkspaceConfig` from Task 4. `SettingsPane` and `WorkspaceSave` from Task 5. `parsePreviewWidth`, `applyPreviewWidth`, `previewWidthMessage`, and `parsePreviewWidthMessage` stay. Remove `STORAGE_KEY`, `readPreviewWidth`, `writePreviewWidth`, and `readInitialPreviewWidth`.
- Produces: workbench state `previewWidth` starts at `wide`. `changePreviewWidth(next)` updates memory immediately, posts through the existing preview pane and status bar, and PATCHes `{ previewWidth: next }`. Only the latest request may set or clear `widthError`. A successful width PATCH fills `workspace` only when it is still null. `saveWorkspace` PATCHes the four workspace fields and replaces the snapshot. The command-center title is still the startup meta name. The Explorer column is a flex column with the 设置 button pinned to the bottom. `settingsOpen` survives collapsing the sidebar. Escape closes Quick Open first; a later Escape leaves settings and unmounts the form.

- [ ] **Step 1: Write the failing tests**

Replace the first test in `web/src/features/status-bar/StatusBar.test.tsx` with:

```tsx
it("posts the width message and does not touch localStorage", async () => {
  const user = userEvent.setup();
  const getItem = vi.fn();
  vi.stubGlobal("localStorage", {
    getItem,
    setItem: vi.fn(),
    removeItem: vi.fn(),
  });

  const postMessage = vi.fn();
  const onPreviewWidthChange = vi.fn();
  const view = render(
    <StatusBar
      currentPath="docs/sample.md"
      previewWidth="wide"
      widthError="预览宽度未能写入配置"
      onPreviewWidthChange={onPreviewWidthChange}
      getPreviewWindow={() => ({ postMessage }) as unknown as Window}
    />,
  );

  const trigger = within(view.container).getByRole("button", { name: "较宽" });
  expect(trigger.getAttribute("title")).toBe("预览宽度未能写入配置");
  await user.click(trigger);
  await user.click(within(view.container).getByRole("menuitemradio", { name: "全宽" }));

  expect(getItem).not.toHaveBeenCalled();
  expect(onPreviewWidthChange).toHaveBeenCalledWith("full");
  expect(postMessage).toHaveBeenCalledWith(
    previewWidthMessage("full"),
    window.location.origin,
  );
});

it("omits the width title when there is no error", () => {
  const view = render(
    <StatusBar
      currentPath="docs/sample.md"
      previewWidth="wide"
      widthError={null}
      onPreviewWidthChange={() => {}}
      getPreviewWindow={() => null}
    />,
  );
  expect(
    within(view.container).getByRole("button", { name: "较宽" }).getAttribute("title"),
  ).toBeNull();
});
```

Add `widthError={null}` to the other `StatusBar` renders already in that file.

Add to `web/src/md/MarkdownViewer.test.tsx`:

```tsx
it("boots at wide and does not read localStorage", () => {
  vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("skip load")));
  const getItem = vi.fn(() => "full");
  vi.stubGlobal("localStorage", { getItem, setItem: vi.fn(), removeItem: vi.fn() });
  render(<MarkdownViewer initialPath="docs/a.md" />);
  expect(document.documentElement.getAttribute("data-md-width")).toBe("wide");
  expect(getItem).not.toHaveBeenCalled();
});
```

In `web/src/lib/preview-width.test.ts`, delete the `STORAGE_KEY`, `readPreviewWidth`, and `writePreviewWidth` imports and the `memoryStorage` helper. Delete the tests `readPreviewWidth reads and parses`, `readPreviewWidth defaults when missing or storage throws`, `writePreviewWidth stores parsed mode`, and `writePreviewWidth swallows setItem throw`. Replace the `constants` test with:

```ts
it("defaults and labels", () => {
  expect(DEFAULT_WIDTH).toBe("wide");
  expect(WIDTH_LABELS).toEqual({ standard: "标宽", wide: "较宽", full: "全宽" });
});
```

Create `web/src/app/WorkbenchApp.settings.test.tsx`:

```tsx
import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { WorkbenchApp } from "./WorkbenchApp";

const tree = {
  name: "",
  path: "",
  type: "dir",
  children: [
    {
      name: "docs",
      path: "docs",
      type: "dir",
      children: [{ name: "sample.md", path: "docs/sample.md", type: "file" }],
    },
  ],
};

const config = {
  name: "notes",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "full",
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stubApis(hooks?: {
  configGet?: () => Response | Promise<Response>;
  configPatch?: (body: string) => Response | Promise<Response>;
}) {
  const calls: { url: string; method: string; body: string | null }[] = [];
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? "GET";
    const body = typeof init?.body === "string" ? init.body : null;
    calls.push({ url, method, body });
    if (url.includes("/api/tree")) return Promise.resolve(json(tree));
    if (url.includes("/api/meta")) {
      return Promise.resolve(json({ name: "demo", watchEnabled: true }));
    }
    if (url.includes("/api/config") && method === "PATCH") {
      const sent = JSON.parse(body || "{}") as Record<string, unknown>;
      return Promise.resolve(hooks?.configPatch?.(body ?? "") ?? json({ ...config, ...sent }));
    }
    if (url.includes("/api/config")) {
      return Promise.resolve(hooks?.configGet?.() ?? json(config));
    }
    return Promise.resolve(new Response("no", { status: 404 }));
  });
  return calls;
}

function patchBodies(calls: { method: string; body: string | null }[]) {
  return calls.filter((call) => call.method === "PATCH").map((call) => call.body);
}

beforeEach(() => {
  sessionStorage.clear();
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    },
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("Workbench settings", () => {
  it("swaps the tree and patches preview width", async () => {
    const user = userEvent.setup();
    const calls = stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    expect(settings).toHaveAttribute("aria-pressed", "false");

    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("notes");
    const aside = view.getByRole("complementary", { name: "Explorer" });
    expect(aside.firstElementChild).toHaveTextContent("设置");
    expect(within(aside).queryByRole("button", { name: "Expand all" })).toBeNull();
    expect(settings).toHaveAttribute("aria-pressed", "true");

    await user.click(view.getByRole("radio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls)).toEqual([JSON.stringify({ previewWidth: "standard" })]);
    });

    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(settings);
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    await user.click(settings);
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });

  it("closes quick open before leaving settings", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await view.findByRole("textbox", { name: "名称" });
    await user.click(view.getByRole("button", { name: "demo" }));
    expect(view.getByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(view.getByRole("textbox", { name: "名称" })).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
  });

  it("keeps the draft while the sidebar is collapsed", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
  });

  it("patches preview width from the status bar", async () => {
    const user = userEvent.setup();
    const calls = stubApis();
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "docs" });
    await user.click(view.getByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    await user.click(await view.findByRole("button", { name: "全宽" }));
    await user.click(view.getByRole("menuitemradio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls).at(-1)).toBe(JSON.stringify({ previewWidth: "standard" }));
    });
  });

  it("retries a failed config read", async () => {
    const user = userEvent.setup();
    let reads = 0;
    stubApis({
      configGet() {
        reads += 1;
        if (reads === 1) return json({ error: "无法读取配置" }, 500);
        return json(config);
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(await view.findByRole("button", { name: "重试" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });

  it("ignores an older failed width write", async () => {
    const user = userEvent.setup();
    const pending: {
      resolve: (response: Response) => void;
      reject: (error: Error) => void;
    }[] = [];
    stubApis({
      configPatch() {
        return new Promise((resolve, reject) => {
          pending.push({ resolve, reject });
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await view.findByRole("radio", { name: "全宽" });
    await user.click(view.getByRole("radio", { name: "标宽" }));
    await user.click(view.getByRole("radio", { name: "较宽" }));
    await waitFor(() => expect(pending).toHaveLength(2));
    pending[1].resolve(json({ ...config, previewWidth: "wide" }));
    pending[0].reject(new Error("late"));
    await waitFor(() => expect(view.queryByRole("alert")).toBeNull());
    expect(view.getByRole("radio", { name: "较宽" })).toBeChecked();
  });
});
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `npm test -- src/app/WorkbenchApp.settings.test.tsx src/features/status-bar/StatusBar.test.tsx src/md/MarkdownViewer.test.tsx src/lib/preview-width.test.ts`

Working directory: `web`

Expected: FAIL because the settings button does not exist, the viewer still reads storage, and the removed exports are still imported by the old tests.

- [ ] **Step 3: Write the minimal implementation**

In `web/src/lib/preview-width.ts`, delete the `StorageLike` import, `STORAGE_KEY`, `readPreviewWidth`, and `writePreviewWidth`. Keep `DEFAULT_WIDTH`, `parsePreviewWidth`, `isMarkdownPath`, `applyPreviewWidth`, `previewWidthMessage`, and `parsePreviewWidthMessage`.

In `StatusBar.tsx`, replace the width setter:

```tsx
const setPreviewWidth = useCallback(
  (mode: PreviewWidth) => {
    const value = parsePreviewWidth(mode);
    onPreviewWidthChange(value);
    postWidthToPreview(value);
    setMenuOpen(false);
  },
  [onPreviewWidthChange, postWidthToPreview],
);
```

Add `widthError: string | null` to `StatusBarProps`. On the trigger button, set `title={widthError ?? undefined}`. Delete `readInitialPreviewWidth` and the `readPreviewWidth` / `writePreviewWidth` imports. Import `parsePreviewWidth` instead.

In `MarkdownViewer.tsx`, delete the `readPreviewWidth` import. Replace the boot effect with:

```tsx
useEffect(() => {
  applyPreviewWidth(document.documentElement, "wide");
}, []);
```

In `WorkbenchApp.tsx`:

- Remove the `readInitialPreviewWidth` import.
- Add these imports:

```tsx
import { SettingsPane, type WorkspaceSave } from "../features/settings/SettingsPane";
import {
  fetchConfig,
  patchConfig,
  type WorkspaceConfig,
} from "../lib/api";
```
- Import `parsePreviewWidth` only if a call site needs it. The API client already parses.
- State:

```tsx
const [previewWidth, setPreviewWidth] = useState<PreviewWidth>("wide");
const [widthError, setWidthError] = useState<string | null>(null);
const [workspace, setWorkspace] = useState<WorkspaceConfig | null>(null);
const [configError, setConfigError] = useState<string | null>(null);
const [settingsOpen, setSettingsOpen] = useState(false);
const widthRequest = useRef(0);
```

- Load config once:

```tsx
const loadConfig = useCallback(async () => {
  try {
    const cfg = await fetchConfig();
    setWorkspace(cfg);
    setPreviewWidth(cfg.previewWidth);
    setConfigError(null);
  } catch (error) {
    setConfigError(error instanceof Error ? error.message : "无法读取配置");
  }
}, []);

useEffect(() => {
  void loadConfig();
}, [loadConfig]);
```

- Width changes:

```tsx
const changePreviewWidth = useCallback((next: PreviewWidth) => {
  setPreviewWidth(next);
  const request = ++widthRequest.current;
  void patchConfig({ previewWidth: next })
    .then((cfg) => {
      if (widthRequest.current !== request) return;
      setWidthError(null);
      setWorkspace((prev) => prev ?? cfg);
    })
    .catch(() => {
      if (widthRequest.current !== request) return;
      setWidthError("预览宽度未能写入配置");
    });
}, []);

const saveWorkspace = useCallback(async (body: WorkspaceSave) => {
  const cfg = await patchConfig(body);
  setWorkspace(cfg);
  setPreviewWidth(cfg.previewWidth);
}, []);
```

- Escape, registered on bubble so Quick Open's capture listener runs first:

```tsx
useEffect(() => {
  if (!settingsOpen) return;
  function onKeyDown(event: KeyboardEvent) {
    if (event.key !== "Escape" || quickOpenOpen) return;
    event.preventDefault();
    setSettingsOpen(false);
  }
  document.addEventListener("keydown", onKeyDown);
  return () => document.removeEventListener("keydown", onKeyDown);
}, [settingsOpen, quickOpenOpen]);
```

- Pass `widthError={widthError}` and `onPreviewWidthChange={changePreviewWidth}` to `StatusBar`.
- Make the Explorer `aside` `flex h-full min-h-0 flex-col`. Keep the existing collapsed classes. The middle of the column is:

```tsx
<div className="min-h-0 flex-1 overflow-y-auto">
  {settingsOpen ? (
    <SettingsPane
      previewWidth={previewWidth}
      onPreviewWidthChange={changePreviewWidth}
      widthError={widthError}
      workspace={workspace}
      loadError={configError}
      onRetry={() => void loadConfig()}
      onSave={saveWorkspace}
    />
  ) : (
    <nav className="pb-4" aria-label="File tree">
      <ExplorerTree
        root={treeRoot}
        expandedPaths={expandedPaths}
        selectedPath={selectedPath}
        onToggleExpand={toggleExpand}
        onOpenPath={handleOpenPath}
        statusMessage={treeStatus}
      />
    </nav>
  )}
</div>
```

The header label is `settingsOpen ? "设置" : "Explorer"`. Render Expand all, Collapse all, and the divider only when `settingsOpen` is false. Keep Collapse explorer.
- Pin this button as the last child of the aside:

```tsx
<button
  type="button"
  className="mino-chrome-button flex h-header shrink-0 items-center border-t border-split px-3 text-ui text-fg"
  aria-pressed={settingsOpen}
  onClick={() => setSettingsOpen((open) => !open)}
>
  设置
</button>
```

Do not unmount the aside when the sidebar collapses. The existing `invisible` / `inert` classes stay, so the form remains mounted.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `npm test -- src/app/WorkbenchApp.settings.test.tsx src/features/status-bar/StatusBar.test.tsx src/md/MarkdownViewer.test.tsx src/lib/preview-width.test.ts src/styles/no-raw-color.test.ts`

Working directory: `web`

Expected: PASS

Then run: `npm test`

Working directory: `web`

Expected: PASS

- [ ] **Step 5: Rebuild the embedded UI**

Run: `npm run build`

Working directory: `web`

Expected: the command exits 0 and refreshes `internal/ui/dist`.

- [ ] **Step 6: Commit**

```bash
git add web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.settings.test.tsx web/src/features/status-bar/StatusBar.tsx web/src/features/status-bar/StatusBar.test.tsx web/src/lib/preview-width.ts web/src/lib/preview-width.test.ts web/src/md/MarkdownViewer.tsx web/src/md/MarkdownViewer.test.tsx internal/ui/dist
git commit -m "$(cat <<'EOF'
feat(web): open settings from the explorer column

Preview width is saved in the workspace config, and the workbench no longer stores it in localStorage.

EOF
)"
```

---

### Task 7: Document the settings form

**Files:**
- Modify: `README.md`

**Interfaces:**
- Consumes: the behavior shipped in Tasks 1–6
- Produces: the configuration sample includes `preview_width = "wide"`, the field list explains it, the workbench section describes 设置, and the status-bar paragraph no longer mentions `localStorage` or `mino-md-preview-width`.

- [ ] **Step 1: Update the README**

In the configuration sample, add `preview_width = "wide"` after `ignore`. Add this bullet under the field list:

```markdown
- `preview_width`: Markdown preview width, `standard` (标宽), `wide` (较宽), or `full` (全宽). Missing or unrecognized values read as `wide`.
```

Replace the status-bar paragraph with:

```markdown
The status bar is visible at the bottom. For `.md` files it exposes 标宽 / 较宽 / 全宽 (960px / 1400px / fill); the default is 较宽. The choice is stored in `.mino/config.toml` as `preview_width` and applies to all Markdown files. The Explorer settings form edits the same value.
```

Add this workbench bullet after the Explorer bullet:

```markdown
- **Settings** (设置) is the button at the bottom of the Explorer sidebar. It replaces the file tree until it is clicked again. Preview width applies immediately. Name, port, host, and extra ignore patterns are saved into `.mino/config.toml` and apply the next time mino starts. The port field shows the file value; `--port` still wins for the current process. Collapsing the sidebar hides the button with the sidebar.
```

Add this manual-smoke step after the existing list:

```markdown
7. Open 设置, switch the open Markdown file to 全宽, refresh, and confirm the width remains. Save a different workspace name and confirm the command center keeps the current name until mino is restarted.
```

- [ ] **Step 2: Check the old sentence is gone**

Run: `rg -n "mino-md-preview-width" README.md`

Expected: no matches.

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "$(cat <<'EOF'
docs: describe explorer settings and preview_width

The workbench stores Markdown preview width in the workspace config instead of localStorage.

EOF
)"
```

---

## Self-review

Spec coverage:

- Sidebar swap, header, pinned button, collapse, Escape, and Quick Open priority are Task 6.
- Immediate width from both controls, one-field PATCH, iframe message, and no reload are Tasks 5 and 6. The preview pane already posts when `previewWidth` changes.
- Workspace save, restart copy, `--port` copy, host warning, and unchanged command-center title are Tasks 5 and 6.
- Draft discard on leaving the tree, and draft survival across collapse, are Task 6 because the aside stays mounted.
- Validation messages, partial writes, atomic rewrite, comments dropped, unreadable file, and missing file are Tasks 2 and 3.
- Startup flash of 较宽 is the viewer boot in Task 6 plus the config GET that then posts the saved width.
- `localStorage` removal is Task 6. `sessionStorage` and example HTML storage are untouched.
- README is Task 7.

No task uses a placeholder step. `WorkspaceSave`, `SettingsPaneProps`, `Patch`, `Apply`, and `WorkspaceConfig` use the same names in the task that defines them and the task that consumes them.

## Manual check after Task 6

`cd web && npm run build`, then from the repo root `go test ./...` and `go run ./cmd/mino ./example --port 52341`. Walk the README smoke list, including the new step 7. Rebuilding refreshes the committed `internal/ui/dist` assets; commit those assets in the same commit as the UI change if the build changes them.
