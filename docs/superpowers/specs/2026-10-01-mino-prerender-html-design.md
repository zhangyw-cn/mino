# Mino Pre-render to HTML Design

**Date:** 2026-10-01  
**Status:** Approved for planning  
**Form:** Extend Go server with pluggable pre-render + disk cache; Markdown viewer consumes HTML fragments

## Problem

Markdown preview today fetches `/api/raw/` and parses with browser `marked` + `DOMPurify` before highlight / KaTeX / Mermaid. Large documents pay parse cost on every open; rendering also diverges from any future server-side or multi-format pipeline. The original Markdown preview design listed server-side MD→HTML as a non-goal; that constraint is lifted for this work.

## Goals

1. Pre-render catalog Markdown to sanitized HTML **ahead of open** (on scan and on file change), persisted under `.mino/`.
2. Speed up open path: viewer loads HTML fragments, not Markdown source.
3. Unify the MD→HTML step on the server (goldmark GFM); remove browser `marked` and `DOMPurify`.
4. Keep highlight, KaTeX, and Mermaid as client post-processing on the fragment.
5. Design the cache and API so **other file types** can register additional renderers later without renaming packages or endpoints.
6. Preserve iframe viewer shell, TOC, preview width, Mermaid modes, SSE live reload, and HTML app preview.

## Non-Goals

- Implementing non-Markdown renderers in this iteration
- Server-side Mermaid or KaTeX rendering
- Frontend `marked` fallback / dual render path
- Changing SSE protocol or HTML app serving
- Full-text search of Markdown
- Exporting a static site
- Serving companion assets for Markdown (unchanged limitation)

## Approach (chosen)

**Pluggable `prerender` service + disk cache + `GET /api/html/<rel>`; first renderer is Markdown-only.**

Alternatives considered:

1. **Dedicated prerender + `/api/html/` (chosen)** — clear boundaries; extension-agnostic API and cache; viewer shell unchanged.
2. **Fold rendering into Catalog** — shorter call chain; couples tree indexing with HTML cache and is harder to extend/test.
3. **Serve full HTML documents from `/apps/*.md`** — drops TOC, width, Mermaid fullscreen, and postMessage session behavior.

## Architecture

```text
CLI → Config → Catalog
                 │
                 ├─ Scan / watcher (added|changed|removed)
                 ▼
            prerender.Service
                 │  lookup Renderer by path
                 │  Render(src) → sanitized HTML fragment
                 │  Cache under .mino/cache/html/
                 ▼
            HTTP
              /apps/<path>.md   → viewer shell (unchanged)
              /api/html/<path>  → pre-rendered HTML fragment
              /api/raw/<path>   → retained; viewer no longer depends on it

MarkdownViewer:
  fetch /api/html → setHtml → highlight / KaTeX / Mermaid / TOC
  remove marked, DOMPurify, client math preprocess
```

| Unit | Responsibility | Depends on |
|------|----------------|------------|
| `prerender.Renderer` | `CanHandle(path) bool`; `Render([]byte) (html string, error)` | format-specific libs |
| `prerender.Cache` | Disk read/write/invalidate keyed by normalized rel | filesystem under `.mino` |
| `prerender.Service` | Warm on scan; react to watcher; sync render on miss | Catalog events, Renderers, Cache |
| `MarkdownRenderer` | Math preprocess → goldmark GFM → bluemonday; id `markdown-gfm-v3` | goldmark, bluemonday |
| Server | Wire service; expose `/api/html/` | prerender |
| MarkdownViewer | Consume fragment + existing post-process | `/api/html` only for body |

**First iteration:** only `MarkdownRenderer` is registered. Package names, cache root, and `/api/html/` stay format-agnostic. Future file types still need to appear in the catalog (or a separate catalog extension—out of scope here) before `/api/html` will serve them.

## Cache layout and invalidation

```text
.mino/cache/html/
  <sha256(rel)[:2]>/<sha256(rel)>.html
  <sha256(rel)[:2]/<sha256(rel)>.meta.json
```

- `rel` uses catalog normalization (forward slashes). Path hash avoids deep mirrors and unsafe filename characters.
- `.mino` remains ignored (existing ignore rules).

**Meta fields:** `rel`, `renderer` (e.g. `markdown-gfm-v3`), `source_mtime_ns`, `source_size`, `source_sha256`, `built_at`. Freshness uses **renderer id + source SHA-256** (not mtime/size alone), so same-size edits on coarse clocks still invalidate.

| Event | Behavior |
|-------|----------|
| Startup after Scan | For every catalog path with a Renderer: skip if meta fresh; else render and write |
| watcher `added` / `changed` | Async re-render (bounded concurrency, e.g. 2–4 workers) |
| watcher `removed` | Delete `.html` + `.meta.json` |
| `renderer` id change | Meta with old id is stale; re-render |

**Read path (`/api/html`):** catalog + Renderer required. Serve cached HTML if fresh; on miss/stale, **synchronously** render, write cache, then respond—so opens work before warm-up finishes.

Warm-up failure for one file: log and continue; do not block server start. If cache write fails (e.g. disk full), still return a successful sync render when possible; log the write error.

## HTTP, data flow, frontend

| Route | Behavior |
|-------|----------|
| `GET /api/html/<rel>` | `text/html; charset=utf-8` **fragment**; `Cache-Control: no-store`. Missing / no renderer / bad path → 404; render failure → 500 |
| `GET /api/raw/<rel>` | Unchanged; viewer stops calling it |
| `GET /apps/<rel>.md` | Viewer shell + CSP unchanged |

**Open / reload:** Main UI still loads `/apps/<md>?t=…`. Viewer fetches `/api/html/` + `encodePath(rel)`, sets HTML, runs existing layout-effect enhancements (external links, hljs skipping `language-mermaid`, KaTeX, Mermaid blocks, TOC). SSE `changed` → existing `preview-reload` → refetch `/api/html` (cache should already be updated; sync render covers races).

**Markdown HTML contract:** Fenced code emits `<pre><code class="language-…">…</code></pre>` (mermaid → `language-mermaid`) so client post-process stays unchanged. Math preprocess moves to Go and must match current client behavior (no rewrite inside fences; `$` / `$$` and line-level `\[…\]` rules preserved).

**Sanitize:** bluemonday policy aligned with prior DOMPurify intent—forbid `script` / `iframe` / `object` / `embed` / `form`; allow common prose tags plus `class`/`id`, GFM task-list checkbox inputs, `kbd`, and table-cell `text-align` styles only.

**Frontend removals:** `marked`, `DOMPurify`, client `preprocessMath` usage in the viewer parse path. Error UX keeps `failPathChange` / `previewErrorMessage` patterns, sourced from `/api/html` failures.

## Error handling

| Scenario | Behavior |
|----------|----------|
| Warm-up render failure | Log; skip bad cache write; open path may sync-render or surface error |
| Sync render failure on open | HTTP 500; viewer short error + existing preview messages |
| Async re-render failure | Keep previous good cache if present; retry on next GET |
| Cache write failure | Log; response may still succeed from in-memory render |
| Path removed | Cache entry deleted; later GET → 404 |

## Testing

- **Go unit (`prerender`):** GFM fixtures (headings, tables, task lists, strikethrough, fenced code + language); math preprocess leaves fences alone; sanitize strips script; cache hit / mtime stale / renderer-version stale; remove clears cache.
- **Go HTTP:** `/api/html` 200 for catalog `.md`; non-handled extension and path escape → 404; warmed cache content appears in body.
- **Frontend Vitest:** Mock `/api/html`; drop marked-based assertions; keep TOC / width / mermaid coverage as applicable.
- **Manual smoke:** `example/docs/sample.md` open, edit hot-reload, refresh restores path; Network tab shows no `/api/raw` on the preview path.

## Success criteria

1. Opening `.md` does not call `/api/raw` from the viewer.
2. `marked` and `DOMPurify` are removed from the web dependency surface used by preview.
3. Scan and `.md` changes update `.mino/cache/html/` without requiring an open first.
4. Client post-process (highlight, KaTeX, Mermaid, TOC, width) still works on server HTML.
5. Adding a future `Renderer` does not require renaming `/api/html` or the cache root.

## Relationship to prior specs

Supersedes the non-goal “Server-side Markdown-to-HTML as the primary render path” in `2026-08-22-mino-markdown-preview-design.md` for the MD→HTML stage only. Viewer shell, sanitization *intent*, and client Mermaid/KaTeX/highlight remain as evolved by later MD specs.
