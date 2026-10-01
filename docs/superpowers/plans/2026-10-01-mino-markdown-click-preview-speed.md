# Markdown Click Preview Speed Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Explorer and Quick Open clicks that open Markdown show the HTML body and post `preview-ready` before highlight, KaTeX, or Mermaid, while live reload still swaps in a fully enhanced body.

**Architecture:** `enhance-prose.ts` highlights one code block and typesets one formula per call and is loaded with `import()` only after the body is shown. `mermaid-viewport.ts` watches fences with `IntersectionObserver` and imports `MermaidBlock` on the first intersection. `MarkdownViewer` writes `#content` imperatively: clicks assign `innerHTML` and post `preview-ready` immediately; reloads enhance an off-flow staging node, then move its child nodes into `#content`.

**Tech Stack:** React 19, TypeScript, Vite, Vitest, jsdom, highlight.js, KaTeX, Mermaid. Tests run from `web/` with `npm test -- <file>`.

## Global Constraints

- Spec: `docs/superpowers/specs/2026-10-01-mino-markdown-click-preview-speed-design.md`
- Click and first load (`initial`, `preview-navigate`): fetch `/api/html/<path>` with `cache: "no-store"`, assign `#content` `innerHTML` once, mark `http:` / `https:` links `target="_blank"` and `rel="noopener noreferrer"`, assign heading ids, build the TOC, `scrollTo(0, 0)` once, post `preview-ready`, then enhance on the next animation frame.
- A successful empty body still commits, posts `preview-ready`, and starts no block work.
- Prose queues: at most one `pre code` block and one `.math-inline` / `.math-display` element per animation frame. Skip `code.language-mermaid` in the highlight queue.
- Highlight failure: class `render-error`, text `Highlight failed`. Math failure: class `render-error`, text `Math render failed`. Do not post `preview-error`.
- Mermaid observer: iframe viewport (`root: null`), `rootMargin: "400px"`, `threshold: 0`. Install it without importing Mermaid. First intersection imports `MermaidBlock`. Render entered diagrams one at a time in document order. No fences means Mermaid is never imported on the click path.
- Mermaid render failure uses existing `setRenderFailed()` (`Diagram render failed`).
- A newer generation drops fetches, TOC updates, scrolls, `preview-ready`, and enhancement results from the older one. Disconnect the observer.
- Click fetch failure: body text `Failed to load markdown.`, clear TOC, scroll to top, post `preview-ready`, do not enhance.
- Live reload: previous `#content` and TOC stay until a fully enhanced staging tree is swapped in by moving child nodes (do not serialize back through an HTML string). Staging is in the document, out of flow, `visibility: hidden`, width set to `#content`'s `clientWidth`, and must not use `display: none`. Then rebuild TOC and post `preview-ready`. Do not call `scrollTo`. Reload fetch failure posts `preview-error` and leaves the previous body. Reload whose path is not the viewer's current path is ignored.
- `#content` is never passed through `dangerouslySetInnerHTML`. `contentVersion` is only the string passed to `<Toc>`.
- No new preview message types. Do not change `PreviewPane`, `decidePreviewAction`, prerender, `/api/html/`, or Go tests.
- `viewer-main.tsx` must not statically import highlight.js CSS or KaTeX CSS. `MarkdownViewer.tsx` must not statically import `highlight.js`, `katex`, or `./MermaidBlock`.

---

## File Structure

```text
web/src/md/enhance-prose.ts              # NEW: per-block highlight + math; imports hljs, katex, and their CSS
web/src/md/enhance-prose.test.ts         # NEW: queue and failure UI
web/src/md/mermaid-viewport.ts           # NEW: IntersectionObserver; does not import Mermaid
web/src/md/mermaid-viewport.test.ts      # NEW: margin, one-at-a-time, no import without a fence
web/src/md/MermaidBlock.tsx              # ADD renderMermaidFence; keep replaceMermaidBlocksIn for reload
web/src/md/render-mermaid-fence.test.tsx # NEW: generation guard and setRenderFailed
web/src/md/MarkdownViewer.tsx            # Imperative content; fast click path; reload staging
web/src/md/MarkdownViewer.test.tsx       # Ready-before-enhance; reload holds the old body
web/src/md/viewer-main.tsx               # Drop static highlight.js and KaTeX CSS imports
README.md                                # Click shows HTML immediately; reload waits for full enhance
```

Link marking stays in `MarkdownViewer.tsx`. It must not live in `enhance-prose.ts`, because that module imports highlight.js and a click must post `preview-ready` before that import.

Do not modify `web/src/features/preview/PreviewPane.tsx`, `web/src/lib/preview-session.ts`, or `internal/prerender/`.

---

### Task 1: Per-block prose enhancer

**Files:**
- Create: `web/src/md/enhance-prose.ts`
- Create: `web/src/md/enhance-prose.test.ts`

**Interfaces:**
- Consumes: nothing
- Produces:
  - `listCodeBlocks(root: ParentNode): HTMLElement[]` — `pre code` elements that are not `.language-mermaid`, document order
  - `listMathElements(root: ParentNode): HTMLElement[]` — `.math-inline, .math-display`, document order
  - `takeProseQueues(root: ParentNode): { code: HTMLElement[]; math: HTMLElement[] }`
  - `highlightCodeBlock(block: HTMLElement): void`
  - `renderMathElement(el: HTMLElement): void`
  - `drainProseFrame(queues: { code: HTMLElement[]; math: HTMLElement[] }): boolean` — shifts at most one code block and one math element; returns whether either queue still has items

- [ ] **Step 1: Write the failing test**

Create `web/src/md/enhance-prose.test.ts`:

```ts
import { beforeEach, describe, expect, it, vi } from "vitest";

const hljsApi = vi.hoisted(() => ({
  highlightElement: vi.fn((el: HTMLElement) => {
    el.classList.add("hljs");
  }),
}));

const katexApi = vi.hoisted(() => ({
  render: vi.fn((_tex: string, el: HTMLElement) => {
    el.classList.add("katex");
  }),
}));

vi.mock("highlight.js", () => ({ default: hljsApi }));
vi.mock("katex", () => ({ default: katexApi }));
vi.mock("highlight.js/styles/github-dark.min.css", () => ({}));
vi.mock("katex/dist/katex.min.css", () => ({}));

import {
  drainProseFrame,
  highlightCodeBlock,
  renderMathElement,
  takeProseQueues,
} from "./enhance-prose";

function sampleRoot(): HTMLElement {
  const root = document.createElement("div");
  root.innerHTML = [
    '<pre><code class="language-js">one</code></pre>',
    '<pre><code class="language-js">two</code></pre>',
    '<span class="math-inline">a</span>',
    '<span class="math-inline">b</span>',
    '<pre><code class="language-mermaid">graph TD</code></pre>',
  ].join("");
  document.body.appendChild(root);
  return root;
}

describe("enhance-prose", () => {
  beforeEach(() => {
    document.body.replaceChildren();
    hljsApi.highlightElement.mockImplementation((el: HTMLElement) => {
      el.classList.add("hljs");
    });
    katexApi.render.mockImplementation((_tex: string, el: HTMLElement) => {
      el.classList.add("katex");
    });
  });

  it("drains one code block and one math element per frame, skipping mermaid", () => {
    const root = sampleRoot();
    const queues = takeProseQueues(root);

    expect(queues.code.map((el) => el.textContent)).toEqual(["one", "two"]);
    expect(queues.math.map((el) => el.textContent)).toEqual(["a", "b"]);

    expect(drainProseFrame(queues)).toBe(true);
    expect(root.querySelectorAll("code.hljs").length).toBe(1);
    expect(root.querySelectorAll(".katex").length).toBe(1);
    expect(root.querySelector("code.language-mermaid")?.classList.contains("hljs")).toBe(false);

    expect(drainProseFrame(queues)).toBe(false);
    expect(root.querySelectorAll("code.hljs").length).toBe(2);
    expect(root.querySelectorAll(".katex").length).toBe(2);
  });

  it("marks a highlight failure on that block only", () => {
    hljsApi.highlightElement.mockImplementation(() => {
      throw new Error("nope");
    });
    const root = sampleRoot();
    const block = root.querySelector("pre code.language-js") as HTMLElement;
    highlightCodeBlock(block);
    expect(block.classList.contains("render-error")).toBe(true);
    expect(block.textContent).toBe("Highlight failed");
    expect(root.querySelectorAll("pre code.language-js").length).toBe(2);
  });

  it("marks a math failure on that element only", () => {
    katexApi.render.mockImplementation(() => {
      throw new Error("nope");
    });
    const root = sampleRoot();
    const el = root.querySelector(".math-inline") as HTMLElement;
    renderMathElement(el);
    expect(el.classList.contains("render-error")).toBe(true);
    expect(el.textContent).toBe("Math render failed");
    expect(root.querySelectorAll(".math-inline").length).toBe(2);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npm test -- src/md/enhance-prose.test.ts`

Expected: FAIL with `Failed to resolve import "./enhance-prose"` (or "Cannot find module").

- [ ] **Step 3: Write minimal implementation**

Create `web/src/md/enhance-prose.ts`:

```ts
import hljs from "highlight.js";
import katex from "katex";
import "highlight.js/styles/github-dark.min.css";
import "katex/dist/katex.min.css";

export type ProseQueues = {
  code: HTMLElement[];
  math: HTMLElement[];
};

export function listCodeBlocks(root: ParentNode): HTMLElement[] {
  return Array.from(root.querySelectorAll("pre code")).filter(
    (el) => !el.classList.contains("language-mermaid"),
  ) as HTMLElement[];
}

export function listMathElements(root: ParentNode): HTMLElement[] {
  return Array.from(root.querySelectorAll(".math-inline, .math-display")) as HTMLElement[];
}

export function takeProseQueues(root: ParentNode): ProseQueues {
  return { code: listCodeBlocks(root), math: listMathElements(root) };
}

export function highlightCodeBlock(block: HTMLElement): void {
  if (block.classList.contains("language-mermaid")) return;
  try {
    hljs.highlightElement(block);
  } catch {
    block.classList.add("render-error");
    block.textContent = "Highlight failed";
  }
}

export function renderMathElement(el: HTMLElement): void {
  try {
    katex.render(el.textContent || "", el, {
      throwOnError: false,
      displayMode: el.classList.contains("math-display"),
    });
  } catch {
    el.classList.add("render-error");
    el.textContent = "Math render failed";
  }
}

export function drainProseFrame(queues: ProseQueues): boolean {
  const code = queues.code.shift();
  if (code?.isConnected) highlightCodeBlock(code);
  const math = queues.math.shift();
  if (math?.isConnected) renderMathElement(math);
  return queues.code.length > 0 || queues.math.length > 0;
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npm test -- src/md/enhance-prose.test.ts`

Expected: PASS (3 tests).

- [ ] **Step 5: Commit**

```bash
git add web/src/md/enhance-prose.ts web/src/md/enhance-prose.test.ts
git commit -m "$(cat <<'EOF'
feat(web): add per-frame markdown prose enhancer

Highlight and KaTeX can run one block per frame after the body is shown.
EOF
)"
```

---

### Task 2: Viewport Mermaid scheduling

**Files:**
- Create: `web/src/md/mermaid-viewport.ts`
- Create: `web/src/md/mermaid-viewport.test.ts`
- Modify: `web/src/md/MermaidBlock.tsx` (add `renderMermaidFence` after `replaceMermaidBlocksIn`)
- Create: `web/src/md/render-mermaid-fence.test.tsx`

**Interfaces:**
- Consumes: `renderMermaidFence` added in this task; `createMermaidBlock` / `setRenderFailed` already in `web/src/lib/mermaid-block.ts`
- Produces:
  - `renderMermaidFence(code: HTMLElement, gen: number, currentGen: () => number): Promise<void>` from `web/src/md/MermaidBlock.tsx`
  - `export type MermaidRenderer = { renderFence(code: HTMLElement, gen: number, currentGen: () => number): Promise<void> }`
  - `observeMermaidFences(options: { container: HTMLElement; gen: number; currentGen: () => number; loadRenderer: () => Promise<MermaidRenderer> }): () => void`
  - The disconnect function sets the scheduler closed and calls `observer.disconnect()`

- [ ] **Step 1: Write the failing viewport test**

Create `web/src/md/mermaid-viewport.test.ts`:

```ts
import { afterEach, describe, expect, it, vi } from "vitest";
import { observeMermaidFences, type MermaidRenderer } from "./mermaid-viewport";

type FakeEntry = { target: Element; isIntersecting: boolean };

class FakeIO {
  static last: FakeIO | null = null;
  observed: Element[] = [];
  disconnected = false;
  readonly init: IntersectionObserverInit | undefined;
  constructor(
    private readonly callback: IntersectionObserverCallback,
    init?: IntersectionObserverInit,
  ) {
    this.init = init;
    FakeIO.last = this;
  }
  observe(el: Element) {
    this.observed.push(el);
  }
  unobserve(el: Element) {
    this.observed = this.observed.filter((item) => item !== el);
  }
  disconnect() {
    this.disconnected = true;
  }
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
  emit(targets: Element[], isIntersecting: boolean) {
    const entries = targets.map((target) => ({ target, isIntersecting }) as FakeEntry);
    this.callback(entries as unknown as IntersectionObserverEntry[], this as unknown as IntersectionObserver);
  }
}

function twoFences(): { container: HTMLElement; first: HTMLElement; second: HTMLElement } {
  const container = document.createElement("div");
  container.innerHTML = [
    '<pre><code class="language-mermaid">A</code></pre>',
    '<pre><code class="language-mermaid">B</code></pre>',
  ].join("");
  const codes = Array.from(container.querySelectorAll("code")) as HTMLElement[];
  return { container, first: codes[0], second: codes[1] };
}

describe("observeMermaidFences", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    FakeIO.last = null;
  });

  it("does not load a renderer when there are no fences", () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    const loadRenderer = vi.fn();
    const container = document.createElement("div");
    container.innerHTML = "<p>Hello</p>";
    const stop = observeMermaidFences({
      container,
      gen: 1,
      currentGen: () => 1,
      loadRenderer,
    });
    expect(loadRenderer).not.toHaveBeenCalled();
    expect(FakeIO.last).toBeNull();
    stop();
  });

  it("observes with a 400px viewport margin and renders in document order, one at a time", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    let releaseFirst: (() => void) | null = null;
    const renderFence = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          releaseFirst = resolve;
        }),
    );
    const loadRenderer = vi.fn(async (): Promise<MermaidRenderer> => ({ renderFence }));
    const { container, first, second } = twoFences();

    observeMermaidFences({
      container,
      gen: 1,
      currentGen: () => 1,
      loadRenderer,
    });

    expect(FakeIO.last?.init).toEqual({ root: null, rootMargin: "400px", threshold: 0 });
    expect(loadRenderer).not.toHaveBeenCalled();

    FakeIO.last!.emit([second, first], true);
    await vi.waitFor(() => expect(renderFence).toHaveBeenCalledTimes(1));
    expect(renderFence.mock.calls[0][0]).toBe(first);
    expect(loadRenderer).toHaveBeenCalledTimes(1);

    releaseFirst!();
    await vi.waitFor(() => expect(renderFence).toHaveBeenCalledTimes(2));
    expect(renderFence.mock.calls[1][0]).toBe(second);
  });

  it("drops a queued fence after disconnect", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    let releaseFirst: (() => void) | null = null;
    const renderFence = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          releaseFirst = resolve;
        }),
    );
    const { container, first, second } = twoFences();
    const stop = observeMermaidFences({
      container,
      gen: 1,
      currentGen: () => 1,
      loadRenderer: async () => ({ renderFence }),
    });

    FakeIO.last!.emit([first, second], true);
    await vi.waitFor(() => expect(renderFence).toHaveBeenCalledTimes(1));
    stop();
    expect(FakeIO.last?.disconnected).toBe(true);
    releaseFirst!();
    await Promise.resolve();
    expect(renderFence).toHaveBeenCalledTimes(1);
    expect(renderFence.mock.calls[0][0]).toBe(first);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npm test -- src/md/mermaid-viewport.test.ts`

Expected: FAIL with `Failed to resolve import "./mermaid-viewport"`.

- [ ] **Step 3: Write the viewport scheduler**

Create `web/src/md/mermaid-viewport.ts`:

```ts
export type MermaidRenderer = {
  renderFence(code: HTMLElement, gen: number, currentGen: () => number): Promise<void>;
};

export function observeMermaidFences(options: {
  container: HTMLElement;
  gen: number;
  currentGen: () => number;
  loadRenderer: () => Promise<MermaidRenderer>;
}): () => void {
  const codes = Array.from(
    options.container.querySelectorAll("pre code.language-mermaid"),
  ) as HTMLElement[];
  if (codes.length === 0) return () => {};

  let closed = false;
  let rendering = false;
  let rendererPromise: Promise<MermaidRenderer> | null = null;
  const queue: HTMLElement[] = [];
  const seen = new Set<HTMLElement>();
  const alive = () => !closed && options.gen === options.currentGen();

  async function pump(): Promise<void> {
    if (rendering || !alive()) return;
    rendering = true;
    try {
      while (queue.length > 0 && alive()) {
        rendererPromise ??= options.loadRenderer();
        const renderer = await rendererPromise;
        if (!alive()) return;
        const code = queue.shift();
        if (!code?.isConnected) continue;
        await renderer.renderFence(code, options.gen, options.currentGen);
      }
    } finally {
      rendering = false;
      if (alive() && queue.length > 0) void pump();
    }
  }

  function enqueue(code: HTMLElement) {
    if (!alive() || seen.has(code) || !code.isConnected) return;
    seen.add(code);
    queue.push(code);
    queue.sort((a, b) => {
      if (a === b) return 0;
      const pos = a.compareDocumentPosition(b);
      if (pos & Node.DOCUMENT_POSITION_FOLLOWING) return -1;
      if (pos & Node.DOCUMENT_POSITION_PRECEDING) return 1;
      return 0;
    });
    observer.unobserve(code);
    void pump();
  }

  const observer = new IntersectionObserver(
    (entries) => {
      if (!alive()) return;
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        if (entry.target instanceof HTMLElement) enqueue(entry.target);
      }
    },
    { root: null, rootMargin: "400px", threshold: 0 },
  );

  for (const code of codes) observer.observe(code);

  return () => {
    closed = true;
    observer.disconnect();
  };
}
```

- [ ] **Step 4: Run the viewport test to verify it passes**

Run: `cd web && npm test -- src/md/mermaid-viewport.test.ts`

Expected: PASS (3 tests).

- [ ] **Step 5: Write the failing single-fence test**

Create `web/src/md/render-mermaid-fence.test.tsx`:

```tsx
import { describe, expect, it, vi } from "vitest";

const mermaidApi = vi.hoisted(() => ({
  initialize: vi.fn(),
  run: vi.fn(async () => {}),
}));

vi.mock("mermaid", () => ({ default: mermaidApi }));

import { renderMermaidFence } from "./MermaidBlock";

function fence(source: string): { pre: HTMLElement; code: HTMLElement } {
  const pre = document.createElement("pre");
  const code = document.createElement("code");
  code.className = "language-mermaid";
  code.textContent = source;
  pre.appendChild(code);
  document.body.appendChild(pre);
  return { pre, code };
}

describe("renderMermaidFence", () => {
  it("does not replace the fence when the generation is stale", async () => {
    const { pre, code } = fence("graph TD");
    await renderMermaidFence(code, 1, () => 2);
    expect(pre.isConnected).toBe(true);
    expect(code.isConnected).toBe(true);
    expect(mermaidApi.run).not.toHaveBeenCalled();
    pre.remove();
  });

  it("marks that diagram failed when mermaid.run throws", async () => {
    mermaidApi.run.mockRejectedValueOnce(new Error("bad"));
    const { pre, code } = fence("graph TD");
    await renderMermaidFence(code, 1, () => 1);
    expect(pre.isConnected).toBe(false);
    const failed = document.body.querySelector(".mermaid-diagram.render-error");
    expect(failed?.textContent).toBe("Diagram render failed");
    failed?.closest(".mermaid-block")?.remove();
  });
});
```

- [ ] **Step 6: Run test to verify it fails**

Run: `cd web && npm test -- src/md/render-mermaid-fence.test.tsx`

Expected: FAIL with `renderMermaidFence` is not exported.

- [ ] **Step 7: Add `renderMermaidFence`**

In `web/src/md/MermaidBlock.tsx`, add this export immediately after `replaceMermaidBlocksIn` (leave `replaceMermaidBlocksIn` unchanged):

```ts
export async function renderMermaidFence(
  code: HTMLElement,
  gen: number,
  currentGen: () => number,
): Promise<void> {
  if (gen !== currentGen() || !code.isConnected) return;
  const pre = code.parentElement;
  if (!pre || !code.classList.contains("language-mermaid")) return;
  ensureMermaidInit();
  const inst = createMermaidBlock(code.textContent || "");
  if (gen !== currentGen() || !code.isConnected) return;
  pre.replaceWith(inst.root);
  try {
    await mermaid.run({ nodes: [inst.diagramEl] });
    if (gen !== currentGen()) return;
    inst.cacheBaseSize();
  } catch {
    if (gen !== currentGen()) return;
    inst.setRenderFailed();
  }
}
```

- [ ] **Step 8: Run test to verify it passes**

Run: `cd web && npm test -- src/md/render-mermaid-fence.test.tsx src/md/mermaid-viewport.test.ts`

Expected: PASS.

- [ ] **Step 9: Commit**

```bash
git add web/src/md/mermaid-viewport.ts web/src/md/mermaid-viewport.test.ts \
  web/src/md/MermaidBlock.tsx web/src/md/render-mermaid-fence.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): render Mermaid fences when they near the viewport

The observer does not import Mermaid until a fence intersects the 400px margin.
EOF
)"
```

---

### Task 3: Click path shows HTML before enhancement

**Files:**
- Modify: `web/src/md/MarkdownViewer.tsx`
- Modify: `web/src/md/MarkdownViewer.test.tsx`
- Modify: `web/src/md/viewer-main.tsx`
- Modify: `README.md` (preview bullet and the Markdown preview paragraph)

**Interfaces:**
- Consumes:
  - `takeProseQueues`, `drainProseFrame`, `listCodeBlocks`, `listMathElements`, `highlightCodeBlock`, `renderMathElement` from `./enhance-prose`
  - `observeMermaidFences` from `./mermaid-viewport`
  - `renderMermaidFence` and `replaceMermaidBlocksIn` from `./MermaidBlock` via `import()` only
  - `ensureHeadingIds` from `../lib/toc`
  - `previewNavigateMessage`, `previewReloadMessage`, `previewReadyMessage`, `previewErrorMessage` from `../lib/preview-session`
- Produces: `MarkdownViewer` click/first-load behavior below. Reload staging is Task 4; this task's reload branch must keep today's order so existing reload behavior does not disappear: after fetch, write the new HTML into `#content`, run every prose block, `await replaceMermaidBlocksIn`, then post `preview-ready`. Task 4 replaces that branch.

- [ ] **Step 1: Write the failing click-path tests**

In `web/src/md/MarkdownViewer.test.tsx`, replace the `vi.mock("./MermaidBlock", ...)` block and the test named `ignores stale mermaid paint completion for a newer navigate` with the code below. Keep the other existing tests. Add `previewErrorMessage` to the preview-session import only if a test in this file needs it (the click-failure assertion uses `previewReadyMessage`, already imported).

Hoisted mocks at the top of the file, after the imports of test utilities and before `beforeEach`:

```tsx
const viewportApi = vi.hoisted(() => ({
  observeMermaidFences: vi.fn(() => () => {}),
}));

vi.mock("./mermaid-viewport", () => ({
  observeMermaidFences: (...args: unknown[]) => viewportApi.observeMermaidFences(...args),
}));

vi.mock("./MermaidBlock", () => ({
  replaceMermaidBlocksIn: vi.fn(async () => {}),
  renderMermaidFence: vi.fn(async () => {}),
}));
```

Delete `mermaidFinishByGen`, `holdMermaidPaint`, and the old `vi.mock("./MermaidBlock")`. In `afterEach`, delete the `holdMermaidPaint` / `mermaidFinishByGen` resets. Add `viewportApi.observeMermaidFences.mockClear()` in `beforeEach`.

Replace the stale-mermaid test with:

```tsx
it("posts preview-ready before highlight or the mermaid observer", async () => {
  const frames: FrameRequestCallback[] = [];
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
    frames.push(cb);
    return frames.length;
  });
  vi.stubGlobal("cancelAnimationFrame", vi.fn());
  const postMessage = vi.fn();
  vi.stubGlobal("parent", { postMessage });
  const html = [
    "<h1>Title</h1>",
    '<pre><code class="language-js">one</code></pre>',
    '<pre><code class="language-js">two</code></pre>',
    '<a href="https://example.com/docs">Docs</a>',
  ].join("");
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(html, { status: 200, headers: { "Content-Type": "text/html" } }),
    ),
  );

  const view = render(<MarkdownViewer initialPath="docs/a.md" />);
  await waitFor(() => {
    expect(postMessage).toHaveBeenCalledWith(
      previewReadyMessage("docs/a.md"),
      window.location.origin,
    );
  });

  const content = view.container.querySelector("#content");
  expect(content?.querySelector("h1")?.textContent).toBe("Title");
  expect(content?.querySelector("h1")?.id).toBeTruthy();
  expect(content?.querySelectorAll("code.hljs").length).toBe(0);
  expect(viewportApi.observeMermaidFences).not.toHaveBeenCalled();
  const link = content?.querySelector("a");
  expect(link?.getAttribute("target")).toBe("_blank");
  expect(link?.getAttribute("rel")).toBe("noopener noreferrer");
  expect(window.scrollTo).toHaveBeenCalledWith(0, 0);

  const first = frames.splice(0, frames.length);
  for (const cb of first) cb(0);
  await waitFor(() => expect(viewportApi.observeMermaidFences).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(frames.length).toBeGreaterThan(0));

  const second = frames.splice(0, frames.length);
  for (const cb of second) cb(0);
  await waitFor(() => {
    expect(content?.querySelectorAll("code.hljs").length).toBe(1);
  });
});

it("posts preview-ready for an empty body and does not start enhancement", async () => {
  const raf = vi.fn();
  vi.stubGlobal("requestAnimationFrame", raf);
  const postMessage = vi.fn();
  vi.stubGlobal("parent", { postMessage });
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response("  ", { status: 200 })),
  );
  render(<MarkdownViewer initialPath="docs/empty.md" />);
  await waitFor(() => {
    expect(postMessage).toHaveBeenCalledWith(
      previewReadyMessage("docs/empty.md"),
      window.location.origin,
    );
  });
  expect(raf).not.toHaveBeenCalled();
  expect(viewportApi.observeMermaidFences).not.toHaveBeenCalled();
  const { replaceMermaidBlocksIn } = await import("./MermaidBlock");
  expect(replaceMermaidBlocksIn).not.toHaveBeenCalled();
});
```

Replace `shows an error when /api/html fails` with:

```tsx
it("shows an error when /api/html fails", async () => {
  const postMessage = vi.fn();
  vi.stubGlobal("parent", { postMessage });
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(new Response("", { status: 500 })),
  );
  const view = render(<MarkdownViewer initialPath="docs/bad.md" />);
  await waitFor(() => {
    expect(view.container.querySelector("#error")?.textContent).toBe(
      "Failed to load markdown.",
    );
  });
  expect(postMessage).toHaveBeenCalledWith(
    previewReadyMessage("docs/bad.md"),
    window.location.origin,
  );
  expect(viewportApi.observeMermaidFences).not.toHaveBeenCalled();
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npm test -- src/md/MarkdownViewer.test.tsx`

Expected: FAIL in `posts preview-ready before highlight or the mermaid observer` because the current viewer highlights inside `useLayoutEffect` before `preview-ready`, and never calls `observeMermaidFences`.

- [ ] **Step 3: Implement the click path**

Replace `web/src/md/MarkdownViewer.tsx` with:

```tsx
import { useCallback, useEffect, useRef, useState } from "react";
import { closeMermaidFullscreen } from "../lib/mermaid-block";
import {
  kindId,
  parsePreviewMessage,
  previewErrorMessage,
  previewReadyMessage,
} from "../lib/preview-session";
import {
  applyPreviewWidth,
  parsePreviewWidthMessage,
  readPreviewWidth,
} from "../lib/preview-width";
import { ensureHeadingIds, type TocItem } from "../lib/toc";
import { observeMermaidFences } from "./mermaid-viewport";
import { Toc } from "./Toc";

export function encodePath(p: string): string {
  return p.split("/").map(encodeURIComponent).join("/");
}

function postPreview(
  message:
    | ReturnType<typeof previewReadyMessage>
    | ReturnType<typeof previewErrorMessage>
    | null,
) {
  if (!message) return;
  try {
    parent.postMessage(message, window.location.origin);
  } catch {
    /* cross-origin guard */
  }
}

function markExternalLinks(root: ParentNode) {
  root.querySelectorAll("a[href]").forEach((a) => {
    const href = a.getAttribute("href") || "";
    if (/^https?:\/\//i.test(href)) {
      a.setAttribute("target", "_blank");
      a.setAttribute("rel", "noopener noreferrer");
    }
  });
}

type LoadMode = "initial" | "navigate" | "reload";

export function MarkdownViewer({ initialPath }: { initialPath: string }) {
  const [currentPath, setCurrentPath] = useState(initialPath);
  const [contentVersion, setContentVersion] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [tocItems, setTocItems] = useState<TocItem[]>([]);
  const contentRef = useRef<HTMLElement>(null);
  const requestGen = useRef(0);
  const currentRel = useRef(initialPath);
  const stopEnhanceRef = useRef<(() => void) | null>(null);

  const stopEnhance = useCallback(() => {
    stopEnhanceRef.current?.();
    stopEnhanceRef.current = null;
  }, []);

  const failPathChange = useCallback((rel: string, msg: string) => {
    closeMermaidFullscreen();
    const content = contentRef.current;
    if (content) content.innerHTML = "";
    setContentVersion("");
    setError(msg);
    setCurrentPath(rel);
    currentRel.current = rel;
    setTocItems([]);
    window.scrollTo(0, 0);
    postPreview(previewReadyMessage(rel));
  }, []);

  const startDeferredEnhance = useCallback((content: HTMLElement, gen: number) => {
    let cancelled = false;
    let raf = 0;
    let disconnect = () => {};
    const alive = () => !cancelled && gen === requestGen.current;
    const cancel = () => {
      cancelled = true;
      if (raf) cancelAnimationFrame(raf);
      disconnect();
    };
    raf = requestAnimationFrame(() => {
      if (!alive()) return;
      disconnect = observeMermaidFences({
        container: content,
        gen,
        currentGen: () => requestGen.current,
        loadRenderer: async () => {
          const mod = await import("./MermaidBlock");
          return {
            renderFence: (code, fenceGen, currentGen) =>
              mod.renderMermaidFence(code, fenceGen, currentGen),
          };
        },
      });
      if (!alive()) {
        disconnect();
        return;
      }
      void (async () => {
        const prose = await import("./enhance-prose");
        if (!alive()) return;
        const queues = prose.takeProseQueues(content);
        const step = () => {
          if (!alive()) return;
          if (!prose.drainProseFrame(queues)) return;
          raf = requestAnimationFrame(step);
        };
        raf = requestAnimationFrame(step);
      })();
    });
    return cancel;
  }, []);

  const paintFast = useCallback(
    (rel: string, clean: string, gen: number) => {
      const content = contentRef.current;
      if (!content || gen !== requestGen.current) return;
      closeMermaidFullscreen();
      content.replaceChildren();
      content.innerHTML = clean;
      markExternalLinks(content);
      const headings = Array.from(content.querySelectorAll("h1, h2, h3")) as HTMLElement[];
      setTocItems(ensureHeadingIds(headings));
      setError(null);
      setContentVersion(clean);
      setCurrentPath(rel);
      currentRel.current = rel;
      window.scrollTo(0, 0);
      postPreview(previewReadyMessage(rel));
      if (!clean.trim()) return;
      stopEnhanceRef.current = startDeferredEnhance(content, gen);
    },
    [startDeferredEnhance],
  );

  const paintReloadNow = useCallback(async (rel: string, clean: string, gen: number) => {
    const content = contentRef.current;
    if (!content || gen !== requestGen.current) return;
    closeMermaidFullscreen();
    content.innerHTML = clean;
    markExternalLinks(content);
    const prose = await import("./enhance-prose");
    if (gen !== requestGen.current) return;
    for (const block of prose.listCodeBlocks(content)) prose.highlightCodeBlock(block);
    for (const el of prose.listMathElements(content)) prose.renderMathElement(el);
    const mermaid = await import("./MermaidBlock");
    if (gen !== requestGen.current) return;
    await mermaid.replaceMermaidBlocksIn(content, gen, () => requestGen.current);
    if (gen !== requestGen.current) return;
    const headings = Array.from(content.querySelectorAll("h1, h2, h3")) as HTMLElement[];
    setTocItems(ensureHeadingIds(headings));
    setError(null);
    setContentVersion(clean);
    setCurrentPath(rel);
    currentRel.current = rel;
    postPreview(previewReadyMessage(rel));
  }, []);

  const loadAndPaint = useCallback(
    async (rel: string, mode: LoadMode) => {
      const gen = ++requestGen.current;
      stopEnhance();
      closeMermaidFullscreen();
      let clean: string;
      try {
        const res = await fetch("/api/html/" + encodePath(rel), { cache: "no-store" });
        if (!res.ok) throw new Error("HTTP " + res.status);
        clean = await res.text();
      } catch {
        if (gen !== requestGen.current) return;
        if (mode === "reload") {
          postPreview(previewErrorMessage(rel));
          return;
        }
        failPathChange(rel, "Failed to load markdown.");
        return;
      }
      if (gen !== requestGen.current) return;
      if (mode === "reload") {
        await paintReloadNow(rel, clean, gen);
        return;
      }
      paintFast(rel, clean, gen);
    },
    [failPathChange, paintFast, paintReloadNow, stopEnhance],
  );

  useEffect(() => {
    applyPreviewWidth(document.documentElement, readPreviewWidth(localStorage));
  }, []);

  useEffect(() => {
    void loadAndPaint(initialPath, "initial");
  }, [initialPath, loadAndPaint]);

  useEffect(() => {
    function onMessage(event: MessageEvent) {
      const width = parsePreviewWidthMessage(
        event.data,
        event.origin,
        window.location.origin,
      );
      if (width) {
        applyPreviewWidth(document.documentElement, width);
        return;
      }
      const parsed = parsePreviewMessage(
        event.data,
        event.origin,
        window.location.origin,
      );
      if (!parsed) return;
      if (parsed.type === "preview-navigate") {
        if (kindId(parsed.path) !== "markdown") return;
        void loadAndPaint(parsed.path, "navigate");
        return;
      }
      if (parsed.type === "preview-reload") {
        if (parsed.path !== currentRel.current) return;
        void loadAndPaint(parsed.path, "reload");
      }
    }
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [loadAndPaint]);

  return (
    <>
      <div className="md-layout flex items-start gap-6 mx-auto px-4">
        <main
          id="content"
          ref={contentRef}
          className="markdown-body flex-1 min-w-0"
          data-path={currentPath}
        />
        <Toc items={tocItems} contentVersion={contentVersion} />
      </div>
      {error ? (
        <p id="error" className="error mx-4">
          {error}
        </p>
      ) : null}
    </>
  );
}
```

In `web/src/md/viewer-main.tsx`, delete these two lines:

```tsx
import "highlight.js/styles/github-dark.min.css";
import "katex/dist/katex.min.css";
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm test -- src/md/MarkdownViewer.test.tsx src/md/enhance-prose.test.ts src/md/mermaid-viewport.test.ts src/md/render-mermaid-fence.test.tsx`

Expected: PASS. `posts preview-ready before highlight or the mermaid observer` passes. Existing fetch, TOC, stale-navigate, width, and error tests still pass.

- [ ] **Step 5: Commit**

```bash
git add web/src/md/MarkdownViewer.tsx web/src/md/MarkdownViewer.test.tsx web/src/md/viewer-main.tsx
git commit -m "$(cat <<'EOF'
feat(web): show markdown HTML before highlight and Mermaid

A click posts preview-ready as soon as the body is committed, then enhances on later frames.
EOF
)"
```

---

### Task 4: Live reload keeps the previous body

**Files:**
- Modify: `web/src/md/MarkdownViewer.tsx` (`paintReloadNow` only)
- Modify: `web/src/md/MarkdownViewer.test.tsx`
- Modify: `README.md`

**Interfaces:**
- Consumes: Task 3's `loadAndPaint` reload branch, `markExternalLinks`, `contentRef`, `requestGen`, `ensureHeadingIds`, and the `./MermaidBlock` / `./enhance-prose` dynamic imports
- Produces: `paintReload` (replace `paintReloadNow`) that stages off-flow, enhances every block, moves child nodes once, then updates TOC and posts `preview-ready`

- [ ] **Step 1: Write the failing reload tests**

Add this import:

```tsx
import {
  previewNavigateMessage,
  previewErrorMessage,
  previewReadyMessage,
  previewReloadMessage,
} from "../lib/preview-session";
```

Replace the Task 3 `vi.mock("./MermaidBlock")` with a holdable mock:

```tsx
const mermaidHold = vi.hoisted(() => ({
  hold: false,
  finish: new Map<number, () => void>(),
}));

vi.mock("./MermaidBlock", () => ({
  replaceMermaidBlocksIn: vi.fn((_container: HTMLElement, gen: number) => {
    if (!mermaidHold.hold) return Promise.resolve();
    return new Promise<void>((resolve) => {
      mermaidHold.finish.set(gen, resolve);
    });
  }),
  renderMermaidFence: vi.fn(async () => {}),
}));
```

In `beforeEach`, set `mermaidHold.hold = false` and `mermaidHold.finish.clear()`.

Add these tests inside `describe("MarkdownViewer")`:

```tsx
it("keeps the previous body until reload enhancement finishes", async () => {
  const postMessage = vi.fn();
  vi.stubGlobal("parent", { postMessage });
  vi.stubGlobal("scrollTo", vi.fn());
  let calls = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      calls += 1;
      const body = calls === 1 ? "<h1>Old Title</h1><p>OLD BODY</p>" : "<h1>New Title</h1><p>NEW BODY</p><pre><code class=\"language-mermaid\">g</code></pre>";
      return new Response(body, { status: 200, headers: { "Content-Type": "text/html" } });
    }),
  );
  const view = render(<MarkdownViewer initialPath="docs/a.md" />);
  await waitFor(() => {
    expect(view.container.querySelector("#content")?.textContent).toContain("OLD BODY");
    expect(view.container.querySelector("#toc-nav")?.textContent).toContain("Old Title");
  });
  const scrolls = (window.scrollTo as ReturnType<typeof vi.fn>).mock.calls.length;
  mermaidHold.hold = true;
  dispatchParentMessage(previewReloadMessage("docs/a.md"));
  await waitFor(() => expect(mermaidHold.finish.size).toBe(1));
  expect(view.container.querySelector("#content")?.textContent).toContain("OLD BODY");
  expect(view.container.querySelector("#content")?.textContent).not.toContain("NEW BODY");
  expect(view.container.querySelector("#toc-nav")?.textContent).toContain("Old Title");
  expect(view.container.querySelector("#toc-nav")?.textContent).not.toContain("New Title");
  const readyCount = () =>
    postMessage.mock.calls.filter((c) => (c[0] as { type?: string }).type === "preview-ready").length;
  const readyBefore = readyCount();
  const finish = mermaidHold.finish.values().next().value as () => void;
  finish();
  await waitFor(() => {
    expect(view.container.querySelector("#content")?.textContent).toContain("NEW BODY");
    expect(view.container.querySelector("#toc-nav")?.textContent).toContain("New Title");
  });
  expect(readyCount()).toBe(readyBefore + 1);
  expect((window.scrollTo as ReturnType<typeof vi.fn>).mock.calls.length).toBe(scrolls);
});

it("posts preview-error and keeps the body when reload fetch fails", async () => {
  const postMessage = vi.fn();
  vi.stubGlobal("parent", { postMessage });
  let calls = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      calls += 1;
      if (calls === 1) {
        return new Response("<p>KEEP</p>", { status: 200, headers: { "Content-Type": "text/html" } });
      }
      return new Response("", { status: 500 });
    }),
  );
  const view = render(<MarkdownViewer initialPath="docs/a.md" />);
  await waitFor(() => {
    expect(view.container.querySelector("#content")?.textContent).toContain("KEEP");
  });
  dispatchParentMessage(previewReloadMessage("docs/a.md"));
  await waitFor(() => {
    expect(postMessage).toHaveBeenCalledWith(
      previewErrorMessage("docs/a.md"),
      window.location.origin,
    );
  });
  expect(view.container.querySelector("#content")?.textContent).toContain("KEEP");
});

it("drops a reload staging tree when a newer click wins", async () => {
  const postMessage = vi.fn();
  vi.stubGlobal("parent", { postMessage });
  let calls = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      calls += 1;
      const url = String(input);
      if (url.includes("b.md")) {
        return new Response("<p>CLICK B</p>", { status: 200, headers: { "Content-Type": "text/html" } });
      }
      const body = calls === 1 ? "<p>OLD</p>" : "<p>RELOAD</p>";
      return new Response(body, { status: 200, headers: { "Content-Type": "text/html" } });
    }),
  );
  const view = render(<MarkdownViewer initialPath="docs/a.md" />);
  await waitFor(() => {
    expect(view.container.querySelector("#content")?.textContent).toContain("OLD");
  });
  mermaidHold.hold = true;
  dispatchParentMessage(previewReloadMessage("docs/a.md"));
  await waitFor(() => expect(mermaidHold.finish.size).toBe(1));
  dispatchParentMessage(previewNavigateMessage("docs/b.md"));
  await waitFor(() => {
    expect(view.container.querySelector("#content")?.textContent).toContain("CLICK B");
  });
  const finish = mermaidHold.finish.values().next().value as () => void;
  finish();
  await new Promise((r) => setTimeout(r, 20));
  expect(view.container.querySelector("#content")?.textContent).toContain("CLICK B");
  expect(view.container.querySelector("#content")?.textContent).not.toContain("RELOAD");
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npm test -- src/md/MarkdownViewer.test.tsx`

Expected: FAIL in `keeps the previous body until reload enhancement finishes` because `paintReloadNow` writes `NEW BODY` into `#content` before `replaceMermaidBlocksIn` resolves.

- [ ] **Step 3: Replace `paintReloadNow` with staging swap**

Replace `paintReloadNow` in `web/src/md/MarkdownViewer.tsx` with:

```tsx
const paintReload = useCallback(async (rel: string, clean: string, gen: number) => {
  const content = contentRef.current;
  if (!content || gen !== requestGen.current) return;
  const staging = document.createElement("div");
  staging.setAttribute("data-md-staging", "");
  staging.style.position = "absolute";
  staging.style.left = "0";
  staging.style.top = "0";
  staging.style.visibility = "hidden";
  staging.style.pointerEvents = "none";
  staging.style.width = `${content.clientWidth}px`;
  document.body.appendChild(staging);
  staging.innerHTML = clean;
  try {
    if (gen !== requestGen.current) return;
    markExternalLinks(staging);
    const stagedHeadings = Array.from(staging.querySelectorAll("h1, h2, h3")) as HTMLElement[];
    ensureHeadingIds(stagedHeadings);
    const prose = await import("./enhance-prose");
    if (gen !== requestGen.current) return;
    for (const block of prose.listCodeBlocks(staging)) prose.highlightCodeBlock(block);
    for (const el of prose.listMathElements(staging)) prose.renderMathElement(el);
    const mermaid = await import("./MermaidBlock");
    if (gen !== requestGen.current) return;
    await mermaid.replaceMermaidBlocksIn(staging, gen, () => requestGen.current);
    if (gen !== requestGen.current) return;
    const live = contentRef.current;
    if (!live) return;
    live.replaceChildren(...Array.from(staging.childNodes));
    const headings = Array.from(live.querySelectorAll("h1, h2, h3")) as HTMLElement[];
    setTocItems(ensureHeadingIds(headings));
    setError(null);
    setContentVersion(clean);
    setCurrentPath(rel);
    currentRel.current = rel;
    postPreview(previewReadyMessage(rel));
  } finally {
    staging.remove();
  }
}, []);
```

Change the reload call inside `loadAndPaint` from `paintReloadNow` to `paintReload`, and change the `useCallback` dependency array the same way. Do not call `scrollTo` in `paintReload`. Do not set `innerHTML` on `#content` in `paintReload`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm test -- src/md/MarkdownViewer.test.tsx`

Expected: PASS, including the three reload tests and the Task 3 click test.

- [ ] **Step 5: Update the README sentences**

In `README.md`, replace:

`Markdown-to-Markdown opens reuse the viewer document (old body stays until the new render is ready).`

with:

`Markdown-to-Markdown clicks reuse the viewer document and show the new HTML immediately; highlight, formulas, and Mermaid finish after that.`

In the same Live reload bullet, replace:

`a change to the open Markdown file refetches in the existing viewer`

with:

`a change to the open Markdown file refetches in the existing viewer and keeps the previous body until the fully enhanced replacement is ready`

In the Markdown preview section, replace:

`The viewer fetches `/api/html/…` and then runs highlight, KaTeX, and Mermaid client-side.`

with:

`The viewer fetches `/api/html/…`, shows that HTML, then runs highlight, KaTeX, and Mermaid client-side. Mermaid on a click renders when the diagram nears the viewport.`

- [ ] **Step 6: Commit**

```bash
git add web/src/md/MarkdownViewer.tsx web/src/md/MarkdownViewer.test.tsx README.md
git commit -m "$(cat <<'EOF'
feat(web): keep the previous markdown body until reload enhancement finishes

Clicks still show new HTML immediately. A disk change swaps in the enhanced tree once.
EOF
)"
```

---

## Spec coverage

- Click / first-load order, empty body, links, TOC, single scroll, `preview-ready`: Task 3
- Per-frame prose and failure strings: Task 1, wired in Task 3
- Mermaid margin, document order, one-at-a-time, no import without fences, `setRenderFailed`: Task 2, wired in Task 3
- Generation cancel and stale fetch: Task 3 (existing stale-navigate test) and Task 4 (reload loses to click)
- Click fetch failure: Task 3
- Reload staging, no `scrollTo`, `preview-error`, previous TOC until swap: Task 4
- No `dangerouslySetInnerHTML`, no static hljs/katex/mermaid imports: Task 3
- README: Task 4
- Untouched on purpose: `PreviewPane`, preview message shapes, prerender, Go tests
