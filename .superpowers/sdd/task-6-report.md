# Task 6 Report: MarkdownViewer consumes /api/html

Status: DONE
Commit: b3ac0ad "feat(web): load pre-rendered HTML; drop marked and DOMPurify"

## Changes
- `MarkdownViewer.tsx`: fetches `/api/html/<rel>`, sets response text as HTML; removed marked config, DOMPurify sanitize, `preprocessMath`, `languageName`. Post-process (links, hljs, KaTeX, Mermaid, TOC) unchanged. Error "Failed to parse markdown." -> "Failed to render markdown."; fetch failure still "Failed to load markdown.".
- `preprocess.ts`: only `escapeHtml` kept (MermaidBlock uses it); `preprocessMath`/`escapeTex`/helpers removed.
- `preprocess.test.ts`: math cases deleted, replaced by one `escapeHtml` test.
- `MarkdownViewer.test.tsx`: GFM/TOC tests now feed HTML; XSS sanitize tests removed (server-side responsibility, covered by Go prerender tests); added URL assertion (`/api/html/docs/gfm.md`) and HTTP 500 error test.
- `package.json`/lock: removed marked, dompurify, @types/dompurify. No first-party imports remain.
- `catalogSourceURL` Markdown -> `/api/raw` untouched (`preview-url.ts`).
- Rebuilt `internal/ui/dist` + `viewer_template.html` and committed (hashed asset files replaced).

## Evidence
- `cd web && npm test` (after edits and after uninstall): Test Files 15 passed, Tests 140 passed.
- `npm run build`: success.
- `go test ./...`: all packages ok.

## Concerns
- Removed XSS tests in the viewer test; the viewer now trusts server-sanitized HTML.
- `npm audit` reports pre-existing vulnerabilities (not addressed).
- Large diff in dist because of hashed asset renames.
