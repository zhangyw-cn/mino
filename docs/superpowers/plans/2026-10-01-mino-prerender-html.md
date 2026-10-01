# Mino Pre-render to HTML Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pre-render catalog Markdown to sanitized HTML on scan/change into `.mino/cache/html/`, serve fragments via `GET /api/html/`, and make the Markdown viewer consume that HTML (no browser `marked` / `DOMPurify`).

**Architecture:** Add `internal/prerender` with a pluggable `Renderer` interface, disk `Cache`, and `Service` (warm + watcher + sync-on-miss). First renderer is Markdown (`markdown-gfm-v3`: math preprocess → goldmark GFM → bluemonday). Wire from `cmd/mino` and `internal/server`; keep `/apps/*.md` viewer shell and client highlight/KaTeX/Mermaid.

**Tech Stack:** Go 1.24.4; `github.com/yuin/goldmark` (+ GFM extension); `github.com/microcosm-cc/bluemonday`; existing React viewer / Vitest; disk under `<workspace>/.mino/cache/html/`.

## Global Constraints

- Spec: `docs/superpowers/specs/2026-10-01-mino-prerender-html-design.md`
- Only implement Markdown renderer this iteration; API/cache/package names stay format-agnostic
- No server-side Mermaid/KaTeX; no frontend `marked` fallback
- `/api/raw/` remains for asset-ref scanning and debugging; viewer must not call it for body HTML
- `catalogSourceURL` may keep `/api/raw` for Markdown (PreviewPane asset scan) — do not break that
- Sanitize intent matches prior DOMPurify: forbid `script`/`iframe`/`object`/`embed`/`form`; allow prose tags + `class`/`id`
- Code fences must emit `<pre><code class="language-…">` including `language-mermaid`
- Prefer TDD; commit after each task
- Do not invent non-Markdown renderers or static-site export

---

## File Structure

```text
internal/prerender/renderer.go          # Renderer interface + Registry
internal/prerender/math.go              # Port of web preprocessMath
internal/prerender/math_test.go
internal/prerender/markdown.go          # MarkdownRenderer (goldmark + bluemonday)
internal/prerender/markdown_test.go
internal/prerender/cache.go             # Disk cache + meta.json
internal/prerender/cache_test.go
internal/prerender/service.go           # Warm / HandleEvents / HTML(rel)
internal/prerender/service_test.go
internal/catalog/catalog.go             # Add Paths() []string
internal/catalog/catalog_test.go
internal/server/server.go               # Inject Service; GET /api/html/
internal/server/server_test.go
cmd/mino/main.go                        # Create Service, Warm, watcher → HandleEvents
web/src/md/MarkdownViewer.tsx           # fetch /api/html; drop marked/DOMPurify
web/src/lib/preprocess.ts               # Keep escapeHtml; remove preprocessMath
web/src/lib/preprocess.test.ts          # Remove math tests (covered in Go) or shrink to escapeHtml
web/package.json                        # Remove marked, dompurify, @types/dompurify
README.md                               # Document pre-render + /api/html
```

---

### Task 1: Math preprocess in Go

**Files:**
- Create: `internal/prerender/math.go`
- Create: `internal/prerender/math_test.go`

**Interfaces:**
- Consumes: none
- Produces: `func PreprocessMath(source string) string` — behavior matched to `web/src/lib/preprocess.ts` `preprocessMath`

- [ ] **Step 1: Write the failing test**

Create `internal/prerender/math_test.go`:

```go
package prerender_test

import (
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestPreprocessMathFenceNotMath(t *testing.T) {
	src := "```js\nconst x = $foo$\n```"
	out := prerender.PreprocessMath(src)
	if out != src {
		t.Fatalf("fence altered:\n%s", out)
	}
	if strings.Contains(out, "math-inline") || strings.Contains(out, "math-display") {
		t.Fatal("unexpected math wrapper")
	}
}

func TestPreprocessMathAcademicBracket(t *testing.T) {
	src := "See \\[1\\] for details."
	out := prerender.PreprocessMath(src)
	if out != src || strings.Contains(out, "math-display") {
		t.Fatalf("got %q", out)
	}
}

func TestPreprocessMathDisplayBracket(t *testing.T) {
	src := "Before\n\\[\nE = mc^2\n\\]\nAfter"
	out := prerender.PreprocessMath(src)
	if !strings.Contains(out, `<div class="math-display">E = mc^2</div>`) {
		t.Fatalf("got %q", out)
	}
}

func TestPreprocessMathInlineEscapes(t *testing.T) {
	out := prerender.PreprocessMath("$a < b$")
	if !strings.Contains(out, `<span class="math-inline">a &lt; b</span>`) {
		t.Fatalf("got %q", out)
	}
	if strings.Contains(out, "a < b") {
		t.Fatal("raw < leaked")
	}
}

func TestPreprocessMathCurrency(t *testing.T) {
	src := "Costs $5 and $10 total."
	out := prerender.PreprocessMath(src)
	if out != src {
		t.Fatalf("got %q", out)
	}
}

func TestPreprocessMathDisplayDollars(t *testing.T) {
	out := prerender.PreprocessMath("$$x_1$$")
	if !strings.Contains(out, `<div class="math-display">`) || !strings.Contains(out, "x&#95;1") {
		t.Fatalf("got %q", out)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/prerender -run TestPreprocessMath -count=1`

Expected: FAIL (package or `PreprocessMath` undefined).

- [ ] **Step 3: Implement `PreprocessMath`**

Port logic from `web/src/lib/preprocess.ts` into `internal/prerender/math.go` (same fence/indent/inline-code protection, same `$`/`$$`/`\[`/`\(`/escape rules). Export `PreprocessMath`. Keep helpers unexported in the same file.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/prerender -run TestPreprocessMath -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/prerender/math.go internal/prerender/math_test.go
git commit -m "feat(prerender): port markdown math preprocess to Go"
```

---

### Task 2: Renderer interface + MarkdownRenderer

**Files:**
- Create: `internal/prerender/renderer.go`
- Create: `internal/prerender/markdown.go`
- Create: `internal/prerender/markdown_test.go`
- Modify: `go.mod` / `go.sum` (via `go get`)

**Interfaces:**
- Consumes: `PreprocessMath`
- Produces:
  - `type Renderer interface { ID() string; CanHandle(rel string) bool; Render(src []byte) (string, error) }`
  - `type Registry struct` with `NewRegistry(rs ...Renderer)`, `For(rel string) Renderer`
  - `func NewMarkdownRenderer() *MarkdownRenderer` with `ID() == "markdown-gfm-v3"`, `CanHandle` true iff `catalog.IsMarkdown(rel)`
  - `Render`: preprocess → goldmark GFM (`WithUnsafe`) → bluemonday → HTML fragment string

- [ ] **Step 1: Add dependencies**

```bash
go get github.com/yuin/goldmark@v1.7.8
go get github.com/microcosm-cc/bluemonday@v1.0.27
```

(If newer compatible tags exist at implement time, pin a concrete recent tag and record it in the commit.)

- [ ] **Step 2: Write failing MarkdownRenderer tests**

`internal/prerender/markdown_test.go`:

```go
package prerender_test

import (
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestMarkdownRendererGFMAndCode(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	if r.ID() != "markdown-gfm-v1" {
		t.Fatalf("id %q", r.ID())
	}
	if !r.CanHandle("docs/a.md") || r.CanHandle("a.html") {
		t.Fatal("CanHandle mismatch")
	}
	src := "# Hi\n\n|a|b|\n|-|-|\n|1|2|\n\n```js\nconst x = 1\n```\n\n```mermaid\ngraph TD; A-->B\n```\n"
	html, err := r.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h1", "<table", `class="language-js"`, `class="language-mermaid"`, "graph TD"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestMarkdownRendererSanitize(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte(`<script>alert(1)</script>\n\nHello <em>x</em>`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script") || strings.Contains(strings.ToLower(html), "alert(1)") {
		t.Fatalf("script survived: %s", html)
	}
	if !strings.Contains(html, "<em>") {
		t.Fatalf("safe markup stripped: %s", html)
	}
}

func TestRegistryPicksMarkdown(t *testing.T) {
	reg := prerender.NewRegistry(prerender.NewMarkdownRenderer())
	if reg.For("x.md") == nil || reg.For("x.html") != nil {
		t.Fatal("registry lookup")
	}
}
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./internal/prerender -run 'TestMarkdownRenderer|TestRegistry' -count=1`

Expected: FAIL (types undefined).

- [ ] **Step 4: Implement renderer + markdown**

`renderer.go`:

```go
package prerender

type Renderer interface {
	ID() string
	CanHandle(rel string) bool
	Render(src []byte) (string, error)
}

type Registry struct {
	renderers []Renderer
}

func NewRegistry(rs ...Renderer) *Registry {
	return &Registry{renderers: append([]Renderer(nil), rs...)}
}

func (r *Registry) For(rel string) Renderer {
	for _, ren := range r.renderers {
		if ren.CanHandle(rel) {
			return ren
		}
	}
	return nil
}
```

`markdown.go`: use `catalog.IsMarkdown`, `PreprocessMath`, goldmark with `extension.GFM` and `html.WithUnsafe()`, then a bluemonday policy based on `UGCPolicy()` that still allows `class`/`id` globally and does not allow `script`/`iframe`/`object`/`embed`/`form`. Return the sanitized string (no full HTML document wrapper).

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/prerender -count=1`

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/prerender/renderer.go internal/prerender/markdown.go internal/prerender/markdown_test.go
git commit -m "feat(prerender): add Markdown GFM renderer with sanitize"
```

---

### Task 3: Disk cache

**Files:**
- Create: `internal/prerender/cache.go`
- Create: `internal/prerender/cache_test.go`

**Interfaces:**
- Consumes: none (filesystem only)
- Produces:
  - `type Cache struct` via `NewCache(root string)` where `root` is workspace abs path; files under `filepath.Join(root, ".mino", "cache", "html")`
  - `type Meta struct { Rel string; Renderer string; SourceMtimeNs int64; SourceSize int64; SourceSHA256 string; BuiltAt time.Time }`
  - `func (c *Cache) PathsFor(rel string) (htmlPath, metaPath string)`
  - `func (c *Cache) Load(rel string) (html string, meta Meta, ok bool, err error)`
  - `func (c *Cache) Store(rel string, rendererID string, srcInfo os.FileInfo, src []byte, html string) error` — writes `.html` then `.meta.json` (or write temp + rename)
  - `func (c *Cache) Remove(rel string) error` — delete both files; ignore not-exist
  - `func Fresh(meta Meta, rendererID string, src []byte) bool` — true when `meta.Renderer == rendererID` and `SourceSHA256` matches `sha256(src)` (mtime/size are recorded for diagnostics only)

Cache key: `sha256(normalizedRel)` hex; store as `<hex[:2]>/<hex>.html` and `.meta.json`.

- [ ] **Step 1: Write failing cache tests**

```go
func TestCacheStoreLoadFreshAndStale(t *testing.T) {
	root := t.TempDir()
	c := prerender.NewCache(root)
	rel := "docs/a.md"
	src := []byte("# Hi\n")
	path := filepath.Join(root, "docs", "a.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Store(rel, "markdown-gfm-v1", info, src, "<h1>Hi</h1>\n"); err != nil {
		t.Fatal(err)
	}
	html, meta, ok, err := c.Load(rel)
	if err != nil || !ok || html != "<h1>Hi</h1>\n" || meta.Renderer != "markdown-gfm-v1" {
		t.Fatalf("load: html=%q meta=%+v ok=%v err=%v", html, meta, ok, err)
	}
	if !prerender.Fresh(meta, "markdown-gfm-v1", info, src) {
		t.Fatal("expected fresh")
	}
	if prerender.Fresh(meta, "markdown-gfm-v2", info, src) {
		t.Fatal("renderer bump must stale")
	}
	if err := c.Remove(rel); err != nil {
		t.Fatal(err)
	}
	_, _, ok, err = c.Load(rel)
	if err != nil || ok {
		t.Fatal("expected miss after remove")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/prerender -run TestCacheStoreLoadFreshAndStale -count=1`

Expected: FAIL

- [ ] **Step 3: Implement cache**

Implement `cache.go` as specified. On `Store`, `mkdirAll` the shard dir. Prefer write-temp-then-rename for `.html` and `.meta.json`. `Load` returns `ok=false` if either file missing or meta JSON invalid (treat as miss, not hard error unless I/O beyond NotExist).

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/prerender -run TestCache -count=1`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/prerender/cache.go internal/prerender/cache_test.go
git commit -m "feat(prerender): add disk HTML cache under .mino"
```

---

### Task 4: Catalog `Paths` + prerender Service

**Files:**
- Modify: `internal/catalog/catalog.go`
- Modify: `internal/catalog/catalog_test.go`
- Create: `internal/prerender/service.go`
- Create: `internal/prerender/service_test.go`

**Interfaces:**
- Consumes: `Registry`, `Cache`, `Renderer`, `catalog.Catalog`, `catalog.Event`
- Produces:
  - `func (c *Catalog) Paths() []string` — sorted copy of all catalog file rels
  - `type Service struct`
  - `func NewService(workspaceRoot string, cat *catalog.Catalog, reg *Registry, workers int) *Service` — if `workers < 1`, use `2`
  - `func (s *Service) Warm()` — for each `Paths()` with `reg.For != nil`, ensure fresh cache (sync, sequential or limited concurrency OK)
  - `func (s *Service) HandleEvents(evs []catalog.Event)` — `removed` → `Cache.Remove` when renderer would have handled path **or** always Remove for that rel; `added`/`changed` → queue async rebuild for `CanHandle` paths only (ignore HTML-only events)
  - `func (s *Service) HTML(rel string) (html string, err error)` — normalize via catalog rules; require `cat.Has(rel)` and renderer; if cache fresh return it; else read source from workspace, `Render`, `Store` (ignore store error after logging), return HTML. Missing → error that callers map to 404; render failure → error for 500
  - `func (s *Service) Close()` — drain/stop workers (optional but preferred)

Helper for reading source: open with `os.OpenRoot(workspaceRoot)` + `Open(rel)` like server raw handler.

- [ ] **Step 1: Write failing catalog Paths test**

In `catalog_test.go`, after a scan that indexes known files:

```go
paths := cat.Paths()
// assert sorted, contains notes/a.html and notes/readme.md (adjust to fixture), len matches
```

- [ ] **Step 2: Implement `Paths` and pass catalog tests**

```go
func (c *Catalog) Paths() []string {
	c.mu.RLock()
	out := make([]string, 0, len(c.files))
	for rel := range c.files {
		out = append(out, rel)
	}
	c.mu.RUnlock()
	sort.Strings(out)
	return out
}
```

Run: `go test ./internal/catalog -count=1` → PASS

- [ ] **Step 3: Write failing Service tests**

```go
func TestServiceWarmAndHTML(t *testing.T) {
	root := t.TempDir()
	// write docs/sample.md with "# Title\n"
	// catalog.Scan, NewService with Markdown renderer, Warm()
	// assert .mino/cache/html has files (glob or Load)
	html, err := svc.HTML("docs/sample.md")
	// contains <h1
	// change file content, HandleEvents changed, eventually HTML updates
	// remove file from disk + HandleEvents removed → HTML returns error / miss
}
```

Include: first `HTML` before `Warm` still succeeds (sync render). Renderer version: manually `Store` with wrong renderer id then `HTML` re-renders.

- [ ] **Step 4: Implement Service**

Use a buffered job channel + worker goroutines. Deduplicate in-flight paths with a map+mutex if easy; otherwise last-write-wins is acceptable. Log store/render failures with `log.Printf` (or `fmt.Fprintf(os.Stderr, ...)` to match mino style).

- [ ] **Step 5: Run tests**

Run: `go test ./internal/prerender ./internal/catalog -count=1`

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/catalog/catalog.go internal/catalog/catalog_test.go internal/prerender/service.go internal/prerender/service_test.go
git commit -m "feat(prerender): warm cache and serve HTML with sync fallback"
```

---

### Task 5: HTTP `/api/html` + main wiring

**Files:**
- Modify: `internal/server/server.go`
- Modify: `internal/server/server_test.go`
- Modify: `cmd/mino/main.go`
- Modify: `internal/integration/e2e_test.go` (if it constructs `server.New` — update signature)

**Interfaces:**
- Consumes: `*prerender.Service`
- Produces:
  - `server.New(..., pre *prerender.Service)` — store on `Server`; nil service → `/api/html` always 404 (tests should pass a real service)
  - `GET /api/html/<rel>` → `text/html; charset=utf-8`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`; body = fragment
  - main: after `cat.Scan()`, `pre := prerender.NewService(abs, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 2)`; `pre.Warm()`; defer `pre.Close()`; pass into `server.New`; watcher callback:

```go
w, err := watcher.Start(abs, cat, func(evs []catalog.Event) {
	pre.HandleEvents(evs)
	for _, event := range evs {
		hub.Publish(event)
	}
})
```

- [ ] **Step 1: Write failing server tests**

Update `newTestServer` to build a prerender service, `Warm()`, and pass it to `New`.

Add `TestAPIHTML`:

```go
res, err := http.Get(ts.URL + "/api/html/notes/readme.md")
// 200, Content-Type contains text/html, body contains "<h1" or "Hello"
res, err = http.Get(ts.URL + "/api/html/notes/a.html") // 404 — no renderer
res, err = http.Get(ts.URL + "/api/html/../notes/readme.md") // 404
res, err = http.Get(ts.URL + "/api/raw/notes/readme.md") // still 200 (unchanged)
```

- [ ] **Step 2: Run to verify fail**

Run: `go test ./internal/server -run TestAPIHTML -count=1`

Expected: FAIL (route missing or New signature).

- [ ] **Step 3: Implement handler + wire New**

```go
mux.HandleFunc("GET /api/html/", s.htmlHandler)
```

`htmlHandler`: strip prefix, `NormalizeRel`, if `s.pre == nil` → 404; `html, err := s.pre.HTML(rel)`; map not-found vs other errors to 404/500; write headers and body.

Update every `server.New(...)` call site in tests/integration/main.

- [ ] **Step 4: Wire main.go** as in Interfaces.

- [ ] **Step 5: Run tests**

Run: `go test ./internal/server ./internal/integration ./cmd/mino -count=1`

Expected: PASS (cmd may have no tests — that's fine).

- [ ] **Step 6: Commit**

```bash
git add cmd/mino/main.go internal/server/server.go internal/server/server_test.go internal/integration/e2e_test.go
git commit -m "feat(server): expose /api/html and warm prerender on start"
```

---

### Task 6: MarkdownViewer consumes `/api/html`

**Files:**
- Modify: `web/src/md/MarkdownViewer.tsx`
- Modify: `web/src/lib/preprocess.ts` (remove `preprocessMath` and helpers only used by it; keep `escapeHtml`)
- Modify: `web/src/lib/preprocess.test.ts` (delete math cases; optional tiny `escapeHtml` test or delete file if empty)
- Modify: `web/package.json` / `package-lock.json` — remove direct `marked`, `dompurify`, `@types/dompurify` (mermaid may keep its own nested marked — do not fight that)

**Interfaces:**
- Consumes: `GET /api/html/<rel>`
- Produces: viewer sets HTML from response text; no `marked`/`DOMPurify` imports

- [ ] **Step 1: Update viewer fetch path**

Replace `prepareHtml` / raw fetch with:

```ts
const res = await fetch("/api/html/" + encodePath(rel), { cache: "no-store" });
if (!res.ok) throw new Error("HTTP " + res.status);
const clean = await res.text();
// setHtml(clean) — already sanitized server-side
```

Remove `marked` config, `sanitizeHtml`, `preprocessMath` import. Keep post-process `useLayoutEffect` (links, hljs, katex, mermaid, TOC) unchanged.

Error strings: "Failed to load markdown." on fetch failure; on empty/paint issues keep existing patterns. Remove "Failed to parse markdown." branch that existed for `marked.parse` throw, or map 500 to a short render-failed message.

- [ ] **Step 2: Run frontend tests**

```bash
cd web && npm test
```

Expected: PASS. Fix any tests that mocked `/api/raw` for the viewer to mock `/api/html` instead. Do **not** change `catalogSourceURL` Markdown → `/api/raw` behavior used by PreviewPane asset scan.

- [ ] **Step 3: Remove deps**

```bash
cd web && npm uninstall marked dompurify @types/dompurify
```

Confirm `MarkdownViewer.tsx` and other first-party files no longer import them.

- [ ] **Step 4: Rebuild embed UI**

```bash
cd web && npm run build
```

Ensures `internal/ui/dist` + viewer template stay in sync if the build pipeline requires it.

- [ ] **Step 5: Commit**

```bash
git add web/src/md/MarkdownViewer.tsx web/src/lib/preprocess.ts web/src/lib/preprocess.test.ts web/package.json web/package-lock.json internal/ui/dist internal/ui/viewer_template.html
git commit -m "feat(web): load pre-rendered HTML; drop marked and DOMPurify"
```

---

### Task 7: README + smoke verification

**Files:**
- Modify: `README.md` (Markdown preview + security mentions of `/api/raw` / DOMPurify)

**Interfaces:**
- Consumes: working server from prior tasks
- Produces: docs matching behavior

- [ ] **Step 1: Update README**

Replace the Markdown preview paragraph that says source is fetched as `text/plain` and parsed with GFM/DOMPurify. New wording:

- Server pre-renders catalog `.md` to sanitized HTML under `.mino/cache/html/` on scan and file change
- Viewer fetches `/api/html/…` then runs highlight / KaTeX / Mermaid client-side
- `/api/raw/` still exposes Markdown source (e.g. tooling); preview body does not use it

Keep trust/security notes; mention `/api/html` as another same-origin API readable by HTML apps if relevant (one short clause).

- [ ] **Step 2: Manual smoke**

```bash
cd web && npm run build
cd .. && go run ./cmd/mino ./example --port 52341
```

Check:

1. Open `docs/sample.md` — renders; Network shows `/api/html/docs/sample.md`, not `/api/raw/...` from the viewer document
2. Confirm `.mino/cache/html/` exists under `example/` with shard files after start
3. Edit `example/docs/sample.md`, save — preview updates
4. TOC / width / a mermaid fence still work

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "docs: describe server-side markdown HTML pre-render"
```

---

## Self-review (plan vs spec)

| Spec requirement | Task |
|------------------|------|
| Pluggable Renderer / Registry | Task 2 |
| Markdown GFM + sanitize + math preprocess | Tasks 1–2 |
| Disk cache `.mino/cache/html/` + meta / renderer id | Task 3 |
| Warm on scan; watcher added/changed/removed | Tasks 4–5 |
| Sync render on miss | Task 4 `HTML` |
| `GET /api/html/` | Task 5 |
| Keep `/apps` shell, `/api/raw`, client post-process | Tasks 5–6 |
| Remove marked/DOMPurify from viewer | Task 6 |
| Extensibility without renaming API/cache root | Tasks 2–5 naming |
| Tests + smoke | Tasks 1–7 |
| Future types need catalog membership | Task 4 `cat.Has` gate |

No TBD placeholders. `server.New` gains a `*prerender.Service` parameter consistently in Task 5. `catalogSourceURL` intentionally stays on `/api/raw` for Markdown.
