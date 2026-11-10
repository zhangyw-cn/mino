# Task 5 Report

Status: DONE

## RED
`go test ./internal/server -run TestAPIHTML -count=1` -> build failed: `too many arguments in call to server.New` (new `pre` param missing).

## GREEN
- Added `htmlHandler` (`GET /api/html/`), `Server.pre`, `New(..., pre)`; ErrNotFound -> 404, other errors -> 500; nil pre -> 404.
- Headers: text/html; charset=utf-8, Cache-Control: no-store, nosniff.
- Updated call sites: server_test.go (helper `newTestPre`), integration e2e_test.go (also calls `pre.HandleEvents` in watcher), cmd/mino/main.go (NewService, Warm, defer Close, HandleEvents before hub.Publish).
- `go test ./internal/server ./internal/integration ./cmd/mino -count=1` PASS; `go test ./...` run, go vet clean.

## Notes
- gofmt -l flags pre-existing files internal/catalog/catalog.go and internal/prerender/cache.go (not touched here).

---

## Review gate (fc16623 → dceb616)

Commit: `dceb616` feat(server): expose /api/html and warm prerender on start

### Spec：**PASS**
### Quality gate：**PASS**

Verified locally: `go test ./internal/server ./internal/integration ./cmd/mino -count=1` → ok.

### Spec checklist

| Requirement (brief / constraints) | Status |
|---|---|
| `server.New(..., pre *prerender.Service)`; store on `Server` | ✅ |
| `GET /api/html/` → fragment; `text/html; charset=utf-8`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff` | ✅ |
| `NormalizeRel`; bad path / empty → 404 | ✅ |
| `pre == nil` → 404 | ✅ (code; no dedicated test) |
| `errors.Is(err, prerender.ErrNotFound)` → 404 | ✅ |
| Other errors (incl. `ErrRender`) → 500 | ✅ (`default` branch; wrapped sentinels from Task 4) |
| `main`: after `Scan`, `NewService(..., 2)`, `Warm()`, `defer Close()`, pass `pre` to `New` | ✅ |
| Watcher: `pre.HandleEvents(evs)` then `hub.Publish` | ✅ (`main.go`, `e2e_test.go`) |
| All `server.New` call sites updated (6 in worktree) | ✅ |
| `TestAPIHTML`: 200 + headers + body; no-renderer `.html`; traversal; raw still 200 | ✅ (+ extra `missing.md` 404) |
| Keep `/api/raw`, `/apps/` markdown shell | ✅ (unchanged in diff) |
| No HTTP scope creep beyond brief | ✅ |

### Findings (severity-ranked)

**Important** — none.

**Minor**

1. **Untested contract paths**: Brief documents `pre == nil` → always 404 and global constraint `ErrRender` → 500; `TestAPIHTML` does not cover either (stub failing renderer or `New(..., nil)` subtest). Implementation matches; regression risk only.
2. **Error mapping style**: `htmlHandler` only branches on `ErrNotFound`; `ErrRender` relies on `default` → 500. Correct with `%w` wrapping; an explicit `errors.Is(err, prerender.ErrRender)` would document intent for future edits.
3. **Switch shape**: `case err == nil:` falls through to header write — readable but easy to mis-edit; equivalent early-return style matches `rawHandler` more closely.

### Summary

Single focused commit wires prerender into HTTP and startup exactly as Task 5 brief; TDD evidence in report RED/GREEN; tests pass. Gate clears with optional follow-up tests for nil-`pre` and render-500.
