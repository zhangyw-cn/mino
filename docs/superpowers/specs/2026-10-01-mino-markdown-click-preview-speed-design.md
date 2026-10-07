# Mino Markdown Click Preview Speed Design

**Date:** 2026-10-01  
**Status:** Approved for planning  
**Scope:** Make Explorer and Quick Open clicks that open a Markdown file show a readable body first, then finish highlight, math, and Mermaid faster  
**Approach:** Commit `/api/html/` HTML and send `preview-ready` before client enhancement. Defer highlight.js and KaTeX to per-frame work, and render Mermaid only near the viewport. Live reload still swaps in a fully enhanced body.

## Problem

Opening a Markdown file feels slow from the click until the text can be read, and the finished preview (highlight, formulas, diagrams) is slow as well.

Two costs stack:

1. The viewer document statically imports highlight.js, KaTeX, and Mermaid, so the first iframe navigation cannot paint until those libraries have been parsed.
2. After `/api/html/` returns, the viewer highlights every code block, typesets every formula, and runs every Mermaid diagram before it posts `preview-ready`. A navigation from an empty preview or from HTML keeps the iframe on the dark pending pane until that signal, so the body stays hidden too.

Markdown-to-Markdown clicks already reuse the viewer document, but they still wait to replace the old body until that same full enhancement finishes.

## Goals

1. Explorer and Quick Open clicks that open a Markdown file show the new HTML body as soon as `/api/html/` returns, then post `preview-ready`.
2. On that click path, after the body is shown, highlight and KaTeX run without blocking the whole document on one turn, and Mermaid runs only for diagrams near the viewport.
3. The viewer entry does not statically import highlight.js, KaTeX, or Mermaid.
4. A newer click cancels enhancement still in flight for the previous file.
5. Live reload keeps today’s rule: the previous body stays visible until the new body is fully enhanced, then one swap posts `preview-ready`.

## Non-Goals

- Changing live-reload ordering, scroll preservation, or its failure behavior, except for the staging swap required to keep the previous body on screen until enhancement finishes
- A separate session-restore feature (restore uses the first-load path below, so it gets the same speedup)
- Prefetch on hover or when a tree row is visible
- Server-side highlight, KaTeX, or Mermaid
- New preview message types, or any change to `decidePreviewAction`, skip-on-same-file, preview width, Quick Open hotkeys, or the empty preview state
- Changing `/api/html/`, the prerender cache, or catalog scanning

## Relationship to existing specs

`2026-08-29-mino-single-iframe-preview-update-design.md` goal 2 says a Markdown-to-Markdown click keeps the old body until the new body is ready, and treats “ready” as the enhanced paint. This spec supersedes that **for clicks only**:

- A click commits the new HTML and posts `preview-ready` before highlight, KaTeX, and Mermaid.
- Live reload still keeps the previous body until the fully enhanced body replaces it.

`2026-10-01-mino-prerender-html-design.md` still holds: the viewer consumes sanitized HTML from `/api/html/`, and highlight, KaTeX, and Mermaid stay client post-processing. This spec only changes **when** that post-processing runs on a click.

## Click path and live reload

Explorer and Quick Open already share one open signal. Both of these clicks use the fast path:

- **First load** (`initial`): empty preview, HTML-to-Markdown, or any new viewer document, including the incidental same-tab restore of the last path.
- **In-place open** (`preview-navigate`): Markdown already showing, user opens a different Markdown file. The new HTML replaces the old body immediately. The old body does not stay until enhancement finishes.

Fast path order:

1. Fetch `/api/html/<path>` with `cache: "no-store"`.
2. Commit that HTML into `#content`.
3. Mark external `http:` / `https:` links with `target="_blank"` and `rel="noopener noreferrer"`.
4. Assign heading ids and build the TOC from `h1`–`h3`.
5. Scroll to the top once.
6. Post `preview-ready` for this path.
7. On the next animation frame, if this generation is still current, start enhancement (below). A successful empty body still commits, posts `preview-ready`, and starts no block work.

**Live reload** (`preview-reload`) does not use the fast path. It fetches the same URL, fully enhances a staging tree (including the same external-link attributes), swaps that tree into `#content`, assigns heading ids on the swapped headings, rebuilds the TOC, and only then posts `preview-ready`. Heading ids are not assigned while the staging tree shares the document with the visible body, so the two trees do not carry duplicate ids. Until the swap, `#content` still shows the pre-reload body and the previous TOC, and an open Mermaid fullscreen overlay stays up. The viewer does not call `scrollTo` on reload. A reload whose path does not match the viewer’s current path is ignored.

A click increments the request generation. A reload does not: it keeps that generation and carries its own ticket. A reload is applied only while its path is still the path on screen. Fetches, TOC updates, scrolls, `preview-ready`, and enhancement results from an older click are dropped. A reload that finishes after a newer click has painted is dropped the same way.

Refreshing the tab reopens the last file through `initial`, so it follows the fast path. There is no restore-only code.

## Enhancement after the body is shown

`#content` is filled imperatively. React does not pass the document through `dangerouslySetInnerHTML` on later renders. A click assigns `innerHTML` once from the fetched string, then enhancement mutates those nodes in place. A reload moves already-enhanced child nodes in once. TOC and other React state updates must not assign `innerHTML` again, or they would wipe highlights, diagrams, and Mermaid listeners.

### Prose

On the frame after `preview-ready`, dynamically import the prose module (highlight.js, KaTeX, and their CSS). The viewer caches that module promise for later files.

When the module is ready, two queues drain on animation frames. Each frame keeps going until about 8 ms has been used, and always finishes at least one code block and one math element when both queues still have work. Skip `code.language-mermaid` and code inside `pre.mermaid-source`. A block that throws keeps the existing failure UI: class `render-error`, text `Highlight failed` or `Math render failed`. Other blocks continue. The article stays. Enhancement failure does not post `preview-error`.

### Mermaid

Install an `IntersectionObserver` without importing Mermaid. Observe each `pre code.language-mermaid`. Use the iframe viewport as root, `rootMargin: "400px"`, and `threshold: 0`.

Until a block intersects, it stays source in that `pre`. The first intersection dynamically imports `MermaidBlock` (which imports Mermaid). Diagrams that have entered the margin render one at a time, in document order, through the existing Code / Preview block. A diagram already rendered is not rendered again. Scrolling enqueues newly intersecting diagrams. A render failure uses the existing `setRenderFailed()` state on that block only.

If the document has no Mermaid fences, Mermaid is never imported.

### Cancellation

A new generation disconnects the observer and ignores in-flight highlight, math, and Mermaid results. Only work whose generation is still current may change the DOM. Path changes still close an open Mermaid fullscreen overlay before the new body is shown.

### Reload staging

Reload dynamically imports the prose module and `MermaidBlock`, then enhances **every** code block, formula, and Mermaid diagram before the user sees the new body. Do this on a staging element that is in the document and out of flow: `position: absolute`, `visibility: hidden`, `height: 0`, `overflow: hidden`, not `display: none`. It uses the `markdown-body` class for the same font metrics, with inline padding cleared, `box-sizing: content-box`, and its width set to `#content`’s content box so Mermaid measures the visible column. Reload does not use the per-frame queues or the intersection observer. Fullscreen is closed at the swap, not while the staging tree is still hidden.

When enhancement finishes and the generation is still current, move the staging element’s child nodes into `#content` in one swap (move nodes; do not serialize them back through the HTML string). Then post `preview-ready`. Node move keeps Mermaid listeners that were attached on the staging tree.

## Failures, scroll, and protocol

| Case | Behavior |
| --- | --- |
| Click / first-load fetch fails | Replace the body with `Failed to load markdown.`, clear the TOC, scroll to top, post `preview-ready`. Do not start enhancement. |
| Stale fetch loses to a newer click | Drop the old HTML. Do not post `preview-ready` for the old path. Do not change the current body. |
| One highlight, math, or Mermaid block fails | Mark that block failed. Leave the article. Do not post `preview-error`. |
| Reload fetch fails | Post `preview-error`. Leave the pre-reload body. |
| Reload enhancement loses to a newer click | Drop the staging tree. Do not swap it in and do not post `preview-ready` for the reload. |
| Reload finishes after a newer click has painted | Drop the reload. Leave the newer body. Do not post `preview-ready` for the old path. |

Click and first load scroll to the top once, when the new body is committed. Later enhancement does not scroll. Reload does not change scroll position.

No new message types. The parent still clears the dark pending state only on `preview-ready`. Clicking the file that is already open still skips. Preview width, Quick Open hotkeys inside the iframe, and the empty preview state stay as they are.

## Modules

- `web/src/md/viewer-main.tsx` stops importing `highlight.js/styles/github-dark.min.css` and `katex/dist/katex.min.css`.
- `web/src/md/MarkdownViewer.tsx` stops statically importing `highlight.js`, `katex`, and `./MermaidBlock`. It owns fetch, commit, TOC, scroll, generation, and `preview-ready` / `preview-error`.
- `web/src/md/enhance-prose.ts` is imported only via `import()`. It imports highlight.js, KaTeX, and those two stylesheets, and exports the per-block highlight and math steps used by both paths.
- `web/src/md/MermaidBlock.tsx` stays the Mermaid implementation and is loaded only via `import()`.
- `web/src/md/mermaid-viewport.ts` owns the intersection observer and does not import Mermaid. It calls `import("./MermaidBlock")` on the first intersection.

`PreviewPane` and `preview-session` message shapes stay unchanged.

## Testing

Tests live in `web/src/md/MarkdownViewer.test.tsx` and beside the new prose helper. `PreviewPane` tests stay as they are. No Go, prerender, or cache tests.

- **Click and first load:** after `/api/html/` resolves, `#content` contains the new body and `preview-ready` has been posted while highlight and Mermaid are still unfinished. The existing test that waits for Mermaid before `preview-ready` moves to the reload path only.
- **Stale click:** a slower response must not post `preview-ready` for the old path and must not replace the current body. Keep the existing stale-navigate test.
- **Prose queues:** a frame stops once about 8 ms is spent, and a frame whose work is cheaper than that finishes the remaining blocks. A late result from an old generation does not mutate the new body. Mermaid source panes are not highlighted.
- **Mermaid:** a fence outside the root margin stays `pre code.language-mermaid`. A fence inside the margin is replaced by the existing diagram block and rendered. After the observer is disconnected, a late render does not change the new document. A document with no fences does not import the Mermaid module.
- **Reload:** `preview-ready` is posted only after every enhancement has finished; the pre-reload body remains until that swap; scroll position is unchanged. A failed reload fetch posts `preview-error` and keeps the pre-reload body.
- **Click fetch failure:** the body shows `Failed to load markdown.` and `preview-ready` is posted.
- **TOC:** heading ids exist and TOC items match `h1`–`h3` before enhancement starts.

## Success criteria

From Explorer or Quick Open, the new Markdown body is visible and `preview-ready` has fired before highlight, KaTeX, or Mermaid finish. Visible diagrams and the prose queues then complete without a single synchronous pass over the whole file. Live reload still reveals only a fully enhanced body.
