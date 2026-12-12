import { afterEach, describe, expect, it, vi } from "vitest";
import { renderMathElement } from "../md/enhance-prose";
import { locateSearchLine, revealSearchLine, visibleLines } from "./search-locate";

function documentImpl(doc: Document): { _defaultView: Window | null } | null {
  for (const key of Object.getOwnPropertySymbols(doc)) {
    const impl = (doc as unknown as Record<symbol, { _defaultView?: Window | null } | undefined>)[key];
    if (impl && typeof impl === "object" && "_defaultView" in impl) return impl as { _defaultView: Window | null };
  }
  return null;
}

function docOf(html: string): Document {
  const doc = new DOMParser().parseFromString(html, "text/html");
  const impl = documentImpl(doc);
  const head = doc.head;
  if (!impl || !head) return doc;
  // jsdom installs a <style> sheet only while the document has a default view.
  // DOMParser leaves that null, so lend the test window for the append and put it back.
  const appendChild = head.appendChild.bind(head);
  head.appendChild = <T extends Node>(node: T): T => {
    impl._defaultView = window;
    try {
      return appendChild(node);
    } finally {
      impl._defaultView = null;
    }
  };
  return doc;
}

function linesOf(html: string): string[] {
  return visibleLines([docOf(html).documentElement]);
}

describe("visibleLines", () => {
  it("skips script, style, head, noscript and svg", () => {
    expect(linesOf(`<html><head><title>t</title></head><body>
<script>var secret = "code";</script>
<style>.a{color:red}</style>
<noscript>fallback</noscript>
<svg><text>vector</text></svg>
<p>visible</p></body></html>`)).toEqual(["visible"]);
  });

  it("breaks blocks", () => {
    expect(linesOf("<div>alpha</div><div>beta</div><ul><li>gamma</li><li>delta</li></ul>")).toEqual([
      "alpha",
      "beta",
      "gamma",
      "delta",
    ]);
  });

  it("keeps pre lines and merges other whitespace", () => {
    expect(linesOf("<pre>line one\nline two</pre>")).toEqual(["line one", "line two"]);
    expect(linesOf("<p>hello   world\nnext</p>")).toEqual(["hello world next"]);
  });

  it("reads decoded entities, nbsp, details and table cells", () => {
    expect(linesOf("<p>a &amp; b &lt;c&gt;</p>")).toEqual(["a & b <c>"]);
    expect(linesOf("<p>a\u00a0b</p>")).toEqual(["a b"]);
    expect(linesOf("<details><summary>点击展开</summary>隐藏的正文</details>")).toEqual([
      "点击展开",
      "隐藏的正文",
    ]);
    expect(
      linesOf("<table><caption>表格标题</caption><tr><td>单元格</td></tr></table><select><option>一</option><option>二</option></select>"),
    ).toEqual(["表格标题", "单元格", "一", "二"]);
  });

  it("skips template and iframe and still reads broken markup", () => {
    expect(linesOf("<template>tpl text</template><iframe>fallback text</iframe><p>kept</p>")).toEqual(["kept"]);
    const joined = linesOf("<p>before<div><span>after</p></div></span><<<>").join(" | ");
    expect(joined).toContain("before");
    expect(joined).toContain("after");
  });
});

describe("locateSearchLine", () => {
  it("returns null when the line index or text does not match", () => {
    const doc = docOf("<p>hello</p><p>world</p>");
    expect(locateSearchLine(doc, "a.html", { line: 5, text: "world", ranges: [[0, 5]] })).toBeNull();
    expect(locateSearchLine(doc, "a.html", { line: 1, text: "nope", ranges: [[0, 4]] })).toBeNull();
  });

  it("maps the whole line and the hit onto the live text", () => {
    const doc = docOf("<p>hello world</p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello world",
      ranges: [[6, 11]],
    });
    expect(located).not.toBeNull();
    expect(located!.line.toString()).toBe("hello world");
    expect(located!.hits.map((range) => range.toString())).toEqual(["world"]);
  });

  it("covers the raw whitespace that collapsed into one space", () => {
    const doc = docOf("<p>hello   world</p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello world",
      ranges: [[5, 6]],
    });
    expect(located!.hits[0].toString()).toBe("   ");
  });

  it("covers a collapsed space that crosses text nodes", () => {
    const doc = docOf("<p>hello <em> world</em></p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello world",
      ranges: [[5, 6]],
    });
    expect(located!.hits[0].toString()).toBe("  ");
  });

  it("ignores text outside #content for markdown and fails when it is missing", () => {
    const doc = docOf('<nav>目录里的字</nav><main id="content"><p>正文</p></main>');
    expect(locateSearchLine(doc, "docs/a.md", { line: 0, text: "正文", ranges: [] })!.line.toString()).toBe("正文");
    expect(locateSearchLine(doc, "docs/a.md", { line: 0, text: "目录里的字", ranges: [] })).toBeNull();
    const bare = docOf("<p>正文</p>");
    expect(locateSearchLine(bare, "docs/a.md", { line: 0, text: "正文", ranges: [] })).toBeNull();
  });

  it("returns a line range and no hits when ranges are empty", () => {
    const doc = docOf("<p>hello</p>");
    const located = locateSearchLine(doc, "a.html", { line: 0, text: "hello", ranges: [] });
    expect(located!.line.toString()).toBe("hello");
    expect(located!.hits).toEqual([]);
  });

  it("skips a hit whose endpoints are not integers", () => {
    const doc = docOf("<p>hello</p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello",
      ranges: [[1.5, 4], [0, 2]],
    });
    expect(located!.line.toString()).toBe("hello");
    expect(located!.hits.map((hit) => hit.toString())).toEqual(["he"]);
  });
});

function rect(top: number): DOMRect {
  return {
    top, left: 0, right: 0, bottom: top, width: 0, height: 0, x: 0, y: top,
    toJSON() { return {}; },
  } as DOMRect;
}

class FakeResize {
  static last: FakeResize | null = null;
  static throwOnObserve = false;
  disconnected = false;
  target: Element | null = null;
  constructor(private readonly cb: ResizeObserverCallback) {
    FakeResize.last = this;
  }
  observe(target: Element) {
    this.target = target;
    if (FakeResize.throwOnObserve) throw new Error("observe");
  }
  unobserve() {}
  disconnect() {
    this.disconnected = true;
  }
  fire() {
    this.cb([] as unknown as ResizeObserverEntry[], this as unknown as ResizeObserver);
  }
}

function installResize() {
  FakeResize.last = null;
  (window as Window & { ResizeObserver?: typeof ResizeObserver }).ResizeObserver =
    FakeResize as unknown as typeof ResizeObserver;
}

function boxAt(top: number, height = 20): DOMRect {
  return {
    x: 0, y: top, top, left: 0, right: 120, bottom: top + height, width: 120, height,
    toJSON() { return {}; },
  } as DOMRect;
}

describe("revealSearchLine", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
    document.body.replaceChildren();
    delete (window as Window & { Highlight?: unknown }).Highlight;
    delete (window as Window & { CSS?: unknown }).CSS;
    delete (window as Window & { previewSource?: unknown }).previewSource;
    delete (window as Window & { ResizeObserver?: unknown }).ResizeObserver;
    FakeResize.throwOnObserve = false;
    FakeResize.last = null;
  });

  function setPreviewSource(path: string, html: string) {
    (window as Window & { previewSource?: { path: string; html: string } }).previewSource = { path, html };
  }

  it("scrolls a nested scroller by the 44px margin without Highlight", () => {
    const page = docOf("<p>hello world</p>");
    const scroller = page.createElement("div");
    const paragraph = page.body.querySelector("p")!;
    scroller.appendChild(paragraph);
    page.body.appendChild(scroller);
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    Object.defineProperty(scroller, "scrollHeight", { value: 800 });
    Object.defineProperty(scroller, "clientHeight", { value: 100 });
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const overflowY = el === scroller ? "auto" : "visible";
      return { overflowY } as CSSStyleDeclaration;
    });
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => rect(200);
    scroller.getBoundingClientRect = () => rect(0);
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "hello world", ranges: [[0, 5]],
    });
    expect(cleanup).not.toBeNull();
    expect(scroller.scrollTop).toBe(156);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("opens details, registers both highlights, and clears them after 1600ms", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const page = docOf("<details><p>隐藏的正文</p></details>");
    const highlights = new Map<string, { priority: number }>();
    const deleted: string[] = [];
    (window as unknown as Window & { Highlight: new (...ranges: Range[]) => { ranges: Range[]; priority: number } }).Highlight = class {
      ranges: Range[];
      priority = -1;
      constructor(...ranges: Range[]) { this.ranges = ranges; }
    };
    (window as Window & { CSS: { highlights: { set: (n: string, v: unknown) => void; delete: (n: string) => void } } }).CSS = {
      highlights: {
        set(name: string, value: unknown) { highlights.set(name, value as { priority: number }); },
        delete(name: string) { deleted.push(name); highlights.delete(name); },
      },
    };
    const details = page.querySelector("details")!;
    expect(details.open).toBe(false);
    const originalRect = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => rect(80);
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "隐藏的正文", ranges: [[0, 2]],
    });
    expect(details.open).toBe(true);
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(highlights.has("mino-search-hit")).toBe(true);
    const style = page.querySelector("style[data-mino-search-highlight]");
    expect(style?.textContent).toContain("mino-search-line");
    expect(style?.textContent).toContain("#4493f8) 32%");
    expect(style?.textContent).toContain("background-color: var(--mino-accent, #4493f8);");
    expect(style?.textContent).toContain("color: var(--mino-bg-canvas, #0d1117);");
    expect(style?.textContent).not.toContain("35%");
    const lineHl = highlights.get("mino-search-line") as { priority: number };
    const hitHl = highlights.get("mino-search-hit") as { priority: number };
    expect(lineHl.priority).toBe(0);
    expect(hitHl.priority).toBe(1);
    vi.advanceTimersByTime(1600);
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("style[data-mino-search-highlight]")).toBeNull();
    cleanup?.();
    expect(deleted).toContain("mino-search-line");
    if (originalRect) Range.prototype.getBoundingClientRect = originalRect;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("does not scroll when the line text does not match", () => {
    const page = docOf("<p>hello</p>");
    const scrolled = vi.spyOn(window, "scrollBy");
    expect(revealSearchLine(page, window, "a.html", { line: 0, text: "nope", ranges: [] })).toBeNull();
    expect(scrolled).not.toHaveBeenCalled();
  });

  it("uses a 24% line wash when the preview document is light", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const page = docOf("<p>hello</p>");
    page.documentElement.setAttribute("data-theme", "light");
    const originalRect = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => rect(0);
    (window as Window & { Highlight: new (...ranges: Range[]) => unknown }).Highlight = class {
      constructor(..._ranges: Range[]) {}
    };
    (window as Window & { CSS: { highlights: { set: (n: string, v: unknown) => void; delete: (n: string) => void } } }).CSS = {
      highlights: { set() {}, delete() {} },
    };
    revealSearchLine(page, window, "a.html", { line: 0, text: "hello", ranges: [[0, 2]] });
    expect(page.querySelector("style[data-mino-search-highlight]")?.textContent).toContain("#4493f8) 24%");
    if (originalRect) Range.prototype.getBoundingClientRect = originalRect;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  function installHighlight() {
    const highlights = new Map<string, unknown>();
    (window as unknown as Window & { Highlight: new (...ranges: Range[]) => { ranges: Range[] } }).Highlight = class {
      ranges: Range[];
      constructor(...ranges: Range[]) { this.ranges = ranges; }
    };
    (window as Window & { CSS: { highlights: { set: (n: string, v: unknown) => void; delete: (n: string) => void } } }).CSS = {
      highlights: {
        set(name: string, value: unknown) { highlights.set(name, value); },
        delete(name: string) { highlights.delete(name); },
      },
    };
    return highlights;
  }

  it("shows a callout for display:none and does not change display", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<p style="display:none">隐藏句子</p>');
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "隐藏句子", ranges: [[0, 2]],
    });
    const hidden = page.querySelector("p")!;
    expect(hidden.style.display).toBe("none");
    expect(highlights.has("mino-search-line")).toBe(false);
    const callout = page.querySelector("[data-mino-search-callout]");
    expect(callout?.textContent).toContain("此行在页面上不可见");
    expect(callout?.textContent).toContain("隐藏句子");
    expect(callout?.querySelector("[data-mino-search-callout-hit]")?.textContent).toBe("隐藏");
    expect(callout?.getAttribute("style")).toContain("position:fixed");
    expect(callout?.getAttribute("style")).toContain("pointer-events:none");
    vi.advanceTimersByTime(1600);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    cleanup?.();
  });

  it("shows a callout for hidden, a closed dialog, content-visibility, and a closed popover", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    for (const html of [
      "<p hidden>秘密</p>",
      "<dialog><p>秘密</p></dialog>",
      '<p style="content-visibility:hidden">秘密</p>',
      "<div popover><p>秘密</p></div>",
    ]) {
      const page = docOf(html);
      revealSearchLine(page, window, "a.html", { line: 0, text: "秘密", ranges: [[0, 2]] });
      expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("秘密");
      expect(page.querySelector("dialog")?.open ?? false).toBe(false);
      expect(page.querySelector("[hidden]")?.hasAttribute("hidden") ?? true).toBe(true);
    }
  });

  it("prefers a callout when display:none and visibility:hidden are both set", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p hidden style="visibility:hidden">秘密</p>');
    revealSearchLine(page, window, "a.html", { line: 0, text: "秘密", ranges: [[0, 2]] });
    expect(page.querySelector("p")!.style.visibility).toBe("hidden");
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
  });

  it("renders callout text as text when the line contains markup", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p style="display:none">a &lt;b&gt; c</p>');
    revealSearchLine(page, window, "a.html", {
      line: 0, text: "a <b> c", ranges: [],
    });
    const callout = page.querySelector("[data-mino-search-callout]")!;
    expect(callout.querySelector("b")).toBeNull();
    expect(callout.querySelector("[data-mino-search-callout-hit]")).toBeNull();
    expect(callout.textContent).toContain("a <b> c");
  });

  it("keeps the first of two overlapping callout ranges", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p style="display:none">abcdef</p>');
    revealSearchLine(page, window, "a.html", {
      line: 0, text: "abcdef", ranges: [[0, 3], [2, 5]],
    });
    const hits = page.querySelectorAll("[data-mino-search-callout-hit]");
    expect(Array.from(hits, (hit) => hit.textContent)).toEqual(["abc"]);
  });

  it("scrolls a visible ancestor instead of the display:none node", () => {
    const scrolled = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<section><p style="display:none">藏</p></section>');
    const section = page.querySelector("section")!;
    const rect = {
      x: 0, y: 200, left: 0, top: 200, width: 100, height: 40, right: 100, bottom: 240,
      toJSON() { return {}; },
    } as DOMRect;
    vi.spyOn(section, "getBoundingClientRect").mockReturnValue(rect);
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => rect;
    revealSearchLine(page, window, "a.html", { line: 0, text: "藏", ranges: [] });
    expect(scrolled).toHaveBeenCalledWith(0, 156);
    Range.prototype.getBoundingClientRect = original;
  });

  it("shows a callout for hidden until-found", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p hidden="until-found">秘密</p>');
    revealSearchLine(page, window, "a.html", { line: 0, text: "秘密", ranges: [[0, 2]] });
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("秘密");
  });

  it("shows a callout for visibility collapse with zero height", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<table><tr style="visibility:collapse"><td>秘密</td></tr></table>');
    revealSearchLine(page, window, "a.html", { line: 0, text: "秘密", ranges: [[0, 2]] });
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("秘密");
    expect(page.querySelector("tr")!.style.visibility).toBe("collapse");
  });

  function box(left: number, top: number, width: number, height: number): DOMRect {
    return {
      x: left, y: top, left, top, width, height,
      right: left + width, bottom: top + height,
      toJSON() { return {}; },
    } as DOMRect;
  }

  function mockInsideViewport() {
    const rect = box(0, 80, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [rect]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => rect;
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    return () => {
      Range.prototype.getClientRects = originalClient;
      Range.prototype.getBoundingClientRect = originalBox;
    };
  }

  it("reveals visibility:hidden text and restores the previous value", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const restore = mockInsideViewport();
    const page = docOf('<p style="visibility:hidden">看得见</p>');
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "看得见", ranges: [[0, 2]],
    });
    expect(page.querySelector("p")!.style.visibility).toBe("visible");
    expect(highlights.has("mino-search-hit")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    vi.advanceTimersByTime(1600);
    expect(page.querySelector("p")!.style.visibility).toBe("hidden");
    expect(highlights.has("mino-search-hit")).toBe(false);
    cleanup?.();
    restore();
  });

  it("reveals opacity 0 from a stylesheet rule by removing the override", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const restore = mockInsideViewport();
    const page = docOf("<p>淡出</p>");
    const style = page.createElement("style");
    style.textContent = "p { opacity: 0 }";
    page.head.appendChild(style);
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "淡出", ranges: [[0, 1]],
    });
    expect(page.querySelector("p")!.style.opacity).toBe("1");
    vi.advanceTimersByTime(1600);
    expect(page.querySelector("p")!.style.opacity).toBe("");
    cleanup?.();
    restore();
  });

  it("reveals a collapsed box that still has height", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const restore = mockInsideViewport();
    const page = docOf('<p style="visibility:collapse">折叠</p>');
    vi.spyOn(page.querySelector("p")!, "getBoundingClientRect").mockReturnValue(box(0, 0, 80, 20));
    revealSearchLine(page, window, "a.html", { line: 0, text: "折叠", ranges: [[0, 2]] });
    expect(page.querySelector("p")!.style.visibility).toBe("visible");
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    restore();
  });

  it("clears the previous callout when cleanup runs before the next locate", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p style="display:none">第一行</p>');
    const first = revealSearchLine(page, window, "a.html", {
      line: 0, text: "第一行", ranges: [],
    });
    first?.();
    page.body.innerHTML = "<p>第二行</p>";
    const restore = mockInsideViewport();
    revealSearchLine(page, window, "a.html", { line: 0, text: "第二行", ranges: [[0, 2]] });
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(page.querySelector("style[data-mino-search-highlight]")).not.toBeNull();
    restore();
  });

  it("unclips a line that becomes visible and highlights it", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="overflow:hidden"><p>裁切</p></div>');
    const clipper = page.querySelector("div")!;
    const inside = box(0, 80, 40, 20);
    const outside = box(0, 400, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [clipper.style.overflow === "visible" ? inside : outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => (clipper.style.overflow === "visible" ? inside : outside);
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "裁切", ranges: [[0, 2]] });
    expect(clipper.style.overflow).toBe("visible");
    expect(clipper.style.clip).toBe("auto");
    expect(clipper.style.clipPath).toBe("none");
    expect(highlights.has("mino-search-hit")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("restores overflow-x clip and overflow-y hidden without the shorthand", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="overflow-x: clip; overflow-y: hidden"><p>分轴</p></div>');
    const clipper = page.querySelector("div")!;
    const realGetComputedStyle = window.getComputedStyle.bind(window);
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const style = realGetComputedStyle(el);
      if (el !== clipper) return style;
      return new Proxy(style, {
        get(target, prop, receiver) {
          if (prop === "overflowX" && !target.overflowX) return clipper.style.overflowX;
          if (prop === "overflowY" && !target.overflowY) return clipper.style.overflowY;
          const value = Reflect.get(target, prop, receiver);
          return typeof value === "function" ? value.bind(target) : value;
        },
      });
    });
    const inside = box(0, 80, 40, 20);
    const outside = box(0, 400, 40, 20);
    const opened = () => clipper.style.overflowX === "visible" && clipper.style.overflowY === "visible";
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [opened() ? inside : outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => (opened() ? inside : outside);
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    const cleanup = revealSearchLine(page, window, "a.html", { line: 0, text: "分轴", ranges: [[0, 2]] });
    expect(clipper.style.overflowX).toBe("visible");
    expect(clipper.style.overflowY).toBe("visible");
    expect(clipper.style.overflow).not.toBe("visible");
    expect(highlights.has("mino-search-hit")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    cleanup?.();
    expect(clipper.style.overflowX).toBe("clip");
    expect(clipper.style.overflowY).toBe("hidden");
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("uses a callout when computed overflow stays hidden outside the border box", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="overflow:hidden"><p>仍裁</p></div>');
    const clipper = page.querySelector("div")!;
    const realGetComputedStyle = window.getComputedStyle.bind(window);
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const style = realGetComputedStyle(el);
      if (el !== clipper) return style;
      return new Proxy(style, {
        get(target, prop, receiver) {
          if (prop === "overflow" || prop === "overflowX" || prop === "overflowY") return "hidden";
          const value = Reflect.get(target, prop, receiver);
          return typeof value === "function" ? value.bind(target) : value;
        },
      });
    });
    const outside = box(0, 80, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => outside;
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "仍裁", ranges: [[0, 2]] });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(highlights.has("mino-search-hit")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    expect(clipper.style.overflow).toBe("hidden");
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("uses a callout when the line stays outside the viewport", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<p style="visibility:hidden">远处</p>');
    const away = box(-9000, 0, 20, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [away]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => away;
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "远处", ranges: [[0, 2]] });
    expect(page.querySelector("p")!.style.visibility).toBe("hidden");
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("远处");
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("uses a callout when visibility stays hidden after the write", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const restore = mockInsideViewport();
    const page = docOf('<p style="visibility:hidden">压住</p>');
    const paragraph = page.querySelector("p")!;
    const realGetComputedStyle = window.getComputedStyle.bind(window);
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const style = realGetComputedStyle(el);
      if (el !== paragraph) return style;
      return new Proxy(style, {
        get(target, prop, receiver) {
          if (prop === "visibility") return "hidden";
          const value = Reflect.get(target, prop, receiver);
          return typeof value === "function" ? value.bind(target) : value;
        },
      });
    });
    revealSearchLine(page, window, "a.html", { line: 0, text: "压住", ranges: [[0, 1]] });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("压住");
    restore();
  });

  it("opens visibility and overflow on one ancestor that both hides and clips", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="visibility:hidden;overflow:hidden"><p>双因</p></div>');
    const clipper = page.querySelector("div")!;
    const inside = box(0, 80, 40, 20);
    const outside = box(0, 800, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [clipper.style.overflow === "visible" ? inside : outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => (clipper.style.overflow === "visible" ? inside : outside);
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "双因", ranges: [[0, 2]] });
    expect(clipper.style.visibility).toBe("visible");
    expect(clipper.style.overflow).toBe("visible");
    expect(highlights.has("mino-search-hit")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  function stubPairedOverflow(clipper: HTMLElement) {
    const realGetComputedStyle = window.getComputedStyle.bind(window);
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const style = realGetComputedStyle(el);
      if (el !== clipper) return style;
      return new Proxy(style, {
        get(target, prop, receiver) {
          if (prop === "overflowX") return clipper.style.overflowX === "visible" ? "auto" : "hidden";
          if (prop === "overflowY") return "scroll";
          const value = Reflect.get(target, prop, receiver);
          return typeof value === "function" ? value.bind(target) : value;
        },
      });
    });
  }

  it("scrolls a visible axis that computes back to auto into the border box", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="overflow-x:hidden;overflow-y:scroll"><p>横裁</p></div>');
    const clipper = page.querySelector("div")!;
    stubPairedOverflow(clipper);
    Object.defineProperty(clipper, "scrollWidth", { value: 400 });
    Object.defineProperty(clipper, "clientWidth", { value: 100 });
    const border = box(0, 0, 100, 40);
    const outside = box(180, 8, 40, 20);
    const inside = box(8, 8, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    const current = () => (clipper.scrollLeft === 0 ? outside : inside);
    Range.prototype.getClientRects = (() => [current()]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => current();
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(border);
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "横裁", ranges: [[0, 2]] });
    expect(clipper.scrollLeft).toBe(180 - 44);
    expect(highlights.has("mino-search-hit")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(clipper.style.overflowY).toBe("scroll");
    expect(clipper.style.overflow).not.toBe("visible");
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("leaves the horizontal offset when only the vertical axis misses the box", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<div style="overflow-x:hidden;overflow-y:scroll"><p>竖裁</p></div>');
    const clipper = page.querySelector("div")!;
    stubPairedOverflow(clipper);
    Object.defineProperty(clipper, "scrollWidth", { value: 400 });
    Object.defineProperty(clipper, "clientWidth", { value: 100 });
    clipper.scrollLeft = 15;
    const outsideY = box(10, 80, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [outsideY]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => outsideY;
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "竖裁", ranges: [[0, 2]] });
    expect(clipper.scrollLeft).toBe(15);
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("restores the scroll offset when the line stays outside the border box", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="overflow-x:hidden;overflow-y:scroll"><p>横裁</p></div>');
    const clipper = page.querySelector("div")!;
    stubPairedOverflow(clipper);
    Object.defineProperty(clipper, "scrollWidth", { value: 400 });
    Object.defineProperty(clipper, "clientWidth", { value: 100 });
    clipper.scrollLeft = 30;
    const outside = box(180, 8, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => outside;
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "横裁", ranges: [[0, 2]] });
    expect(highlights.has("mino-search-hit")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    expect(clipper.scrollLeft).toBe(30);
    expect(clipper.style.overflowX).not.toBe("visible");
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("uses a callout when opacity stays 0 after the write", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const restore = mockInsideViewport();
    const page = docOf('<p style="opacity:0">透</p>');
    const paragraph = page.querySelector("p")!;
    const realGetComputedStyle = window.getComputedStyle.bind(window);
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const style = realGetComputedStyle(el);
      if (el !== paragraph) return style;
      return new Proxy(style, {
        get(target, prop, receiver) {
          if (prop === "opacity") return "0";
          const value = Reflect.get(target, prop, receiver);
          return typeof value === "function" ? value.bind(target) : value;
        },
      });
    });
    revealSearchLine(page, window, "a.html", { line: 0, text: "透", ranges: [[0, 1]] });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("透");
    expect(paragraph.style.opacity).toBe("0");
    restore();
  });

  it("opens opacity and overflow on one ancestor that is both transparent and clipped", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="opacity:0;overflow:hidden"><p>双因</p></div>');
    const clipper = page.querySelector("div")!;
    const inside = box(0, 80, 40, 20);
    const outside = box(0, 800, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [clipper.style.overflow === "visible" ? inside : outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => (clipper.style.overflow === "visible" ? inside : outside);
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "双因", ranges: [[0, 2]] });
    expect(clipper.style.opacity).toBe("1");
    expect(clipper.style.overflow).toBe("visible");
    expect(highlights.has("mino-search-hit")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("uses a callout when a computed-auto axis cannot scroll the line into the box", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<div style="overflow-x:hidden;overflow-y:scroll"><p>横裁</p></div>');
    const clipper = page.querySelector("div")!;
    stubPairedOverflow(clipper);
    Object.defineProperty(clipper, "scrollWidth", { value: 100 });
    Object.defineProperty(clipper, "clientWidth", { value: 100 });
    const outside = box(180, 8, 40, 20);
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    Range.prototype.getClientRects = (() => [outside]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => outside;
    vi.spyOn(clipper, "getBoundingClientRect").mockReturnValue(box(0, 0, 100, 40));
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    revealSearchLine(page, window, "a.html", { line: 0, text: "横裁", ranges: [[0, 2]] });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(highlights.has("mino-search-hit")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    expect(clipper.style.overflowX).not.toBe("visible");
    expect(clipper.style.overflowY).toBe("scroll");
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("scrolls a visibility-hidden line without Highlight and still callouts display:none", () => {
    const scrolled = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const restore = mockInsideViewport();
    const hidden = docOf('<p style="visibility:hidden">无接口</p>');
    revealSearchLine(hidden, window, "a.html", { line: 0, text: "无接口", ranges: [[0, 1]] });
    expect(hidden.querySelector("p")!.style.visibility).toBe("visible");
    expect(scrolled).toHaveBeenCalled();
    expect(hidden.querySelector("style[data-mino-search-highlight]")).toBeNull();
    restore();
    const none = docOf('<p style="display:none">无接口</p>');
    revealSearchLine(none, window, "a.html", { line: 0, text: "无接口", ranges: [] });
    expect(none.querySelector("[data-mino-search-callout]")).not.toBeNull();
  });

  it("falls back to highlight when computed style throws", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const real = window.getComputedStyle.bind(window);
    let thrown = false;
    vi.spyOn(window, "getComputedStyle").mockImplementation(((elt: Element) => {
      if (!thrown) {
        thrown = true;
        throw new Error("computed");
      }
      return real(elt);
    }) as typeof window.getComputedStyle);
    // jsdom Range has no layout rect; without this, scroll throws and the outer catch returns null.
    const originalRect = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => box(0, 80, 40, 20);
    const page = docOf("<p>回退</p>");
    const cleanup = revealSearchLine(page, window, "a.html", { line: 0, text: "回退", ranges: [[0, 2]] });
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(cleanup).not.toBeNull();
    if (originalRect) Range.prototype.getBoundingClientRect = originalRect;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("returns null when scrolling throws and leaves no callout", () => {
    vi.spyOn(window, "getComputedStyle").mockImplementation(() => {
      throw new Error("computed");
    });
    vi.spyOn(window, "scrollBy").mockImplementation(() => {
      throw new Error("scroll");
    });
    const page = docOf("<p>失败</p>");
    expect(revealSearchLine(page, window, "a.html", { line: 0, text: "失败", ranges: [] })).toBeNull();
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(page.querySelector("style[data-mino-search-highlight]")).toBeNull();
  });

  it("accepts a second cleanup call", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p style="display:none">两次</p>');
    const cleanup = revealSearchLine(page, window, "a.html", { line: 0, text: "两次", ranges: [] });
    cleanup?.();
    expect(() => cleanup?.()).not.toThrow();
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
  });

  it("keeps the line 44px from the top when content above it grows", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    let top = 80;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(top);
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 1, text: "目标", ranges: [],
    });
    expect(FakeResize.last?.disconnected).toBe(false);
    const calls = (window.scrollBy as ReturnType<typeof vi.fn>).mock.calls.length;
    top = 140;
    FakeResize.last?.fire();
    expect(window.scrollBy).toHaveBeenLastCalledWith(0, 140 - 44);
    top = 44;
    FakeResize.last?.fire();
    expect((window.scrollBy as ReturnType<typeof vi.fn>).mock.calls.length).toBe(calls + 1);
    cleanup?.();
    expect(FakeResize.last?.disconnected).toBe(true);
    top = 200;
    FakeResize.last?.fire();
    expect((window.scrollBy as ReturnType<typeof vi.fn>).mock.calls.length).toBe(calls + 1);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("does not change scrollLeft while sticking", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const scroller = page.body;
    scroller.scrollLeft = 15;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(90);
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    FakeResize.last?.fire();
    expect(scroller.scrollLeft).toBe(15);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("drops the stick immediately when nothing above the line will grow", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf("<p>只有正文</p>");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 0, text: "只有正文", ranges: [] });
    expect(FakeResize.last?.disconnected).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("ignores a mermaid fence more than 400px outside the viewport", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    const page = docOf('<pre><code class="language-mermaid">g</code></pre><p>目标</p>');
    const fence = page.querySelector("pre")!;
    fence.getBoundingClientRect = () => boxAt(-5000, 40);
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    expect(FakeResize.last?.disconnected).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("waits for a nearby mermaid fence and then scrolls once more", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    const page = docOf('<pre><code class="language-mermaid">g</code></pre><p>目标</p>');
    const fence = page.querySelector("pre")!;
    fence.getBoundingClientRect = () => boxAt(20, 40);
    let top = 80;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(top);
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    expect(FakeResize.last?.disconnected).toBe(false);
    fence.remove();
    top = 120;
    FakeResize.last?.fire();
    expect(window.scrollBy).toHaveBeenLastCalledWith(0, 120 - 44);
    expect(FakeResize.last?.disconnected).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("leaves the stick in place when the highlight timer fires", () => {
    installResize();
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    vi.advanceTimersByTime(1600);
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(FakeResize.last?.disconnected).toBe(false);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("switches to a callout when the stuck line is replaced by a mermaid block", () => {
    installResize();
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<pre><code>src</code></pre><pre><code class="language-mermaid">alpha</code></pre>');
    const pre = page.querySelector("pre code.language-mermaid")!.parentElement!;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "alpha", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(true);
    vi.advanceTimersByTime(1000);
    const figure = page.createElement("figure");
    figure.className = "mermaid-block";
    pre.replaceWith(figure);
    FakeResize.last?.fire();
    expect(FakeResize.last?.disconnected).toBe(true);
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("alpha");
    vi.advanceTimersByTime(1599);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    vi.advanceTimersByTime(1);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("switches to a callout when a stuck display formula is rendered in place", () => {
    installResize();
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<pre><code>src</code></pre><div class="math-display">E = mc^2</div>');
    const math = page.querySelector(".math-display");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "E = mc^2", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(math?.isConnected).toBe(true);
    vi.advanceTimersByTime(1000);
    renderMathElement(math as HTMLElement);
    expect(math?.querySelector(".katex")).not.toBeNull();
    expect(math?.isConnected).toBe(true);
    FakeResize.last?.fire();
    expect(FakeResize.last?.disconnected).toBe(true);
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    vi.advanceTimersByTime(1599);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    vi.advanceTimersByTime(1);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("keeps sticking when an inline formula in the sentence fails in place", () => {
    installResize();
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<pre><code>src</code></pre><p>前 <span class="math-inline">E = mc^2</span> 后</p>');
    const formula = page.querySelector(".math-inline")!;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "前 E = mc^2 后", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(true);
    formula.classList.add("render-error");
    formula.textContent = "Math render failed";
    FakeResize.last?.fire();
    expect(FakeResize.last?.disconnected).toBe(false);
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(formula.isConnected).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("keeps the sentence on screen after its inline formula renders and the diagram above grows", () => {
    installResize();
    const scrollBy = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 800 });
    Object.defineProperty(window, "innerHeight", { configurable: true, value: 600 });
    let top = 80;
    const page = docOf('<pre><code class="language-mermaid">A\nB</code></pre><p>前 <span class="math-inline">E = mc^2</span> 后</p>');
    const pre = page.querySelector("pre code.language-mermaid")!.parentElement!;
    pre.getBoundingClientRect = () => boxAt(20, 40);
    const formula = page.querySelector(".math-inline") as HTMLElement;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(top);
    revealSearchLine(page, window, "a.html", { line: 2, text: "前 E = mc^2 后", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(true);
    renderMathElement(formula);
    expect(formula.querySelector(".katex")).not.toBeNull();
    FakeResize.last?.fire();
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(FakeResize.last?.disconnected).toBe(false);
    const figure = page.createElement("figure");
    figure.className = "mermaid-block";
    pre.replaceWith(figure);
    top = 140;
    FakeResize.last?.fire();
    expect(scrollBy).toHaveBeenLastCalledWith(0, 140 - 44);
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("only drops the stick when the range disconnects for another reason", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    page.querySelector("p")!.remove();
    FakeResize.last?.fire();
    expect(FakeResize.last?.disconnected).toBe(true);
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("stops sticking when the resize callback throws and leaves the highlight timer", () => {
    installResize();
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const original = Range.prototype.getBoundingClientRect;
    let blow = false;
    Range.prototype.getBoundingClientRect = () => {
      if (blow) throw new Error("rect");
      return boxAt(80);
    };
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    blow = true;
    FakeResize.last?.fire();
    expect(FakeResize.last?.disconnected).toBe(true);
    expect(highlights.has("mino-search-line")).toBe(true);
    vi.advanceTimersByTime(1600);
    expect(highlights.has("mino-search-line")).toBe(false);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("keeps the highlight when the first stick check throws", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    const query = page.querySelectorAll.bind(page);
    page.querySelectorAll = ((selector: string) => {
      if (selector === ".math-inline, .math-display") throw new Error("settled");
      return query(selector);
    }) as typeof page.querySelectorAll;
    const cleanup = revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(FakeResize.last?.disconnected).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("keeps the highlight when observe throws", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    FakeResize.throwOnObserve = true;
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    const cleanup = revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(FakeResize.last?.disconnected).toBe(true);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("watches the markdown content root and stays while a formula above is unrendered", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<main id="content"><div class="math-display">E = mc^2</div><p>目标</p></main>');
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "docs/a.md", { line: 1, text: "目标", ranges: [] });
    expect(FakeResize.last?.target).toBe(page.querySelector("#content"));
    expect(FakeResize.last?.disconnected).toBe(false);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("stays while an ordinary code block above the line is unhighlighted", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf("<pre><code>src</code></pre><p>目标</p>");
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "目标", ranges: [] });
    expect(FakeResize.last?.disconnected).toBe(false);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("switches to a callout when a formula-only inline line is rendered in place", () => {
    installResize();
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const page = docOf('<pre><code>src</code></pre><p><span class="math-inline">E = mc^2</span></p>');
    const formula = page.querySelector(".math-inline") as HTMLElement;
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 1, text: "E = mc^2", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(true);
    renderMathElement(formula);
    expect(formula.querySelector(".katex")).not.toBeNull();
    expect(formula.isConnected).toBe(true);
    FakeResize.last?.fire();
    expect(FakeResize.last?.disconnected).toBe(true);
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("does not write a zero scroll delta", () => {
    const page = docOf("<p>hello world</p>");
    const scroller = page.createElement("div");
    const paragraph = page.body.querySelector("p")!;
    scroller.appendChild(paragraph);
    page.body.appendChild(scroller);
    const scrollBy = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    Object.defineProperty(scroller, "scrollHeight", { value: 800 });
    Object.defineProperty(scroller, "clientHeight", { value: 100 });
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const overflowY = el === scroller ? "auto" : "visible";
      return { overflowY } as CSSStyleDeclaration;
    });
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => rect(44);
    scroller.getBoundingClientRect = () => rect(0);
    revealSearchLine(page, window, "a.html", { line: 0, text: "hello world", ranges: [] });
    expect(scroller.scrollTop).toBe(0);
    expect(scrollBy).not.toHaveBeenCalled();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("does not stick a callout", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<p style="display:none">藏</p>');
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    revealSearchLine(page, window, "a.html", { line: 0, text: "藏", ranges: [] });
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    expect(FakeResize.last).toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("keeps a horizontal overflow override until the next cleanup when restoring would clamp", () => {
    vi.useFakeTimers();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    const page = docOf('<div style="overflow-x:hidden;overflow-y:scroll"><p>横裁</p></div>');
    const boxEl = page.querySelector("div")!;
    stubPairedOverflow(boxEl);
    Object.defineProperty(boxEl, "scrollWidth", { configurable: true, value: 400 });
    Object.defineProperty(boxEl, "clientWidth", { configurable: true, value: 100 });
    const originalClient = Range.prototype.getClientRects;
    const originalBox = Range.prototype.getBoundingClientRect;
    const outside = box(200, 30, 40, 20);
    const inside = box(8, 30, 40, 20);
    const current = () => (boxEl.scrollLeft === 0 ? outside : inside);
    Range.prototype.getClientRects = (() => [current()]) as unknown as typeof Range.prototype.getClientRects;
    Range.prototype.getBoundingClientRect = () => current();
    boxEl.getBoundingClientRect = () => box(0, 0, 100, 80);
    const cleanup = revealSearchLine(page, window, "a.html", { line: 0, text: "横裁", ranges: [[0, 2]] });
    expect(boxEl.style.getPropertyValue("overflow-x")).toBe("visible");
    expect(boxEl.scrollLeft).toBe(156);
    vi.advanceTimersByTime(1600);
    expect(boxEl.style.getPropertyValue("overflow-x")).toBe("visible");
    expect(boxEl.scrollLeft).toBe(156);
    cleanup?.();
    expect(boxEl.style.getPropertyValue("overflow-x")).toBe("hidden");
    expect(boxEl.scrollLeft).toBe(0);
    Range.prototype.getClientRects = originalClient;
    Range.prototype.getBoundingClientRect = originalBox;
  });

  it("highlights the prose line after a mermaid fence was replaced", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    const source = '<pre><code class="language-mermaid">A\nB</code></pre><p>图后的句子</p><p>图后的句子</p>';
    setPreviewSource("docs/a.md", source);
    const page = docOf(
      '<main id="content"><figure class="mermaid-block"><div>Code</div><div>Preview</div><pre class="mermaid-source"><code>A\nB</code></pre></figure><p>图后的句子</p><p>图后的句子</p></main>',
    );
    const loc = { line: 3, text: "图后的句子", ranges: [[0, 2]] as [number, number][] };
    expect(locateSearchLine(page, "docs/a.md", loc)).toBeNull();
    const cleanup = revealSearchLine(page, window, "docs/a.md", loc);
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    const hit = highlights.get("mino-search-hit") as { ranges: Range[] };
    expect(hit.ranges[0].toString()).toBe("图后");
    expect(page.querySelectorAll("p")[1].textContent).toContain("图后");
    const lineRange = (highlights.get("mino-search-line") as { ranges: Range[] }).ranges[0];
    expect(lineRange.startContainer.parentElement).toBe(page.querySelectorAll("p")[1]);
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("callouts a rendered math block and does not highlight it", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(10);
    setPreviewSource("docs/a.md", '<div class="math-display">E = mc^2</div>');
    const page = docOf('<main id="content"><div class="math-display"><span class="katex">E</span></div></main>');
    revealSearchLine(page, window, "docs/a.md", { line: 0, text: "E = mc^2", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("此行在页面上不可见");
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("E = mc^2");
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("highlights a sentence whose inline formula is still source after the diagram was replaced", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    setPreviewSource(
      "docs/a.md",
      '<pre><code class="language-mermaid">A\nB</code></pre><p>能量 <span class="math-inline">E = mc^2</span> 还在</p>',
    );
    const page = docOf(
      '<main id="content"><figure class="mermaid-block"><div>Code</div><div>Preview</div><pre class="mermaid-source"><code>A\nB</code></pre></figure><p>能量 <span class="math-inline">E = mc^2</span> 还在</p></main>',
    );
    const loc = { line: 2, text: "能量 E = mc^2 还在", ranges: [[0, 2]] as [number, number][] };
    expect(locateSearchLine(page, "docs/a.md", loc)).toBeNull();
    const cleanup = revealSearchLine(page, window, "docs/a.md", loc);
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    const line = highlights.get("mino-search-line") as { ranges: Range[] };
    expect(line.ranges[0].toString()).toContain("E = mc^2");
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(FakeResize.last).not.toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("highlights the later sentence when a formula-only paragraph precedes it", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    setPreviewSource(
      "docs/a.md",
      '<pre><code class="language-mermaid">A\nB</code></pre><p><span class="math-inline">x</span></p><p>能量 <span class="math-inline">E = mc^2</span> 还在</p>',
    );
    const page = docOf(
      '<main id="content"><figure class="mermaid-block"><div>Code</div><div>Preview</div><pre class="mermaid-source"><code>A\nB</code></pre></figure><p><span class="math-inline">x</span></p><p>能量 <span class="math-inline">E = mc^2</span> 还在</p></main>',
    );
    const loc = { line: 3, text: "能量 E = mc^2 还在", ranges: [] as [number, number][] };
    expect(locateSearchLine(page, "docs/a.md", loc)).toBeNull();
    const cleanup = revealSearchLine(page, window, "docs/a.md", loc);
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    const line = highlights.get("mino-search-line") as { ranges: Range[] };
    expect(line.ranges[0].toString()).toContain("能量");
    expect(line.ranges[0].toString()).not.toContain("x");
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(FakeResize.last).not.toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("highlights the formula line when a break follows it in the same paragraph", () => {
    installResize();
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(80);
    setPreviewSource(
      "docs/a.md",
      '<pre><code class="language-mermaid">A\nB</code></pre><p>前 <span class="math-inline">E = mc^2</span> 上<br>下句</p>',
    );
    const page = docOf(
      '<main id="content"><figure class="mermaid-block"><div>Code</div><div>Preview</div><pre class="mermaid-source"><code>A\nB</code></pre></figure><p>前 <span class="math-inline">E = mc^2</span> 上<br>下句</p></main>',
    );
    const loc = { line: 2, text: "前 E = mc^2 上", ranges: [] as [number, number][] };
    expect(locateSearchLine(page, "docs/a.md", loc)).toBeNull();
    const cleanup = revealSearchLine(page, window, "docs/a.md", loc);
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(true);
    const line = highlights.get("mino-search-line") as { ranges: Range[] };
    expect(line.ranges[0].toString()).toContain("E = mc^2");
    expect(line.ranges[0].toString()).not.toContain("下句");
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("returns null when a mermaid source line no longer matches", () => {
    const scrollBy = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    setPreviewSource("docs/a.md", '<pre><code class="language-mermaid">alpha\nbeta</code></pre>');
    const page = docOf('<main id="content"><pre><code class="language-mermaid">alpha\ngamma</code></pre></main>');
    const cleanup = revealSearchLine(page, window, "docs/a.md", { line: 1, text: "beta", ranges: [] });
    expect(cleanup).toBeNull();
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    expect(scrollBy).not.toHaveBeenCalled();
  });

  it("callouts a prose line whose inline math was rewritten", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(10);
    setPreviewSource("docs/a.md", '<p>能量 <span class="math-inline">E = mc^2</span> 还在</p>');
    const page = docOf('<main id="content"><p>能量 <span class="math-inline"><span class="katex">E</span></span> 还在</p></main>');
    revealSearchLine(page, window, "docs/a.md", {
      line: 0, text: "能量 E = mc^2 还在", ranges: [],
    });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("callouts a paragraph whose only content is inline math", () => {
    const scrollBy = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(10);
    setPreviewSource("docs/a.md", '<p><span class="math-inline">E = mc^2</span></p>');
    const page = docOf('<main id="content"><p><span class="math-inline"><span class="katex">E</span></span></p></main>');
    const cleanup = revealSearchLine(page, window, "docs/a.md", { line: 0, text: "E = mc^2", ranges: [] });
    expect(cleanup).not.toBeNull();
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    expect(scrollBy).toHaveBeenCalled();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("returns null when previewSource is for another path", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    setPreviewSource("docs/other.md", "<p>图后的句子</p>");
    const page = docOf('<main id="content"><figure class="mermaid-block"></figure><p>别的</p></main>');
    expect(revealSearchLine(page, window, "docs/a.md", {
      line: 0, text: "图后的句子", ranges: [],
    })).toBeNull();
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
  });

  it("returns null when the stashed line text differs", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    setPreviewSource("docs/a.md", "<p>别的句子</p>");
    const page = docOf('<main id="content"><p>别的句子</p></main>');
    expect(revealSearchLine(page, window, "docs/a.md", {
      line: 0, text: "图后的句子", ranges: [],
    })).toBeNull();
  });

  it("highlights a mermaid source line that is still a pre", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(30);
    setPreviewSource("docs/a.md", '<pre><code class="language-mermaid">alpha\nbeta</code></pre>');
    const page = docOf('<main id="content"><pre><code class="language-mermaid">alpha\nbeta</code></pre></main>');
    revealSearchLine(page, window, "docs/a.md", { line: 1, text: "beta", ranges: [[0, 4]] });
    expect(highlights.has("mino-search-hit")).toBe(true);
    const hit = highlights.get("mino-search-hit") as { ranges: Range[] };
    expect(hit.ranges[0].toString()).toBe("beta");
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("highlights the first line of a later mermaid fence", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(30);
    setPreviewSource(
      "docs/a.md",
      '<pre><code class="language-mermaid">A\nB</code></pre><pre><code class="language-mermaid">alpha\nbeta</code></pre>',
    );
    const page = docOf(
      '<main id="content"><figure class="mermaid-block"><div>Code</div><div>Preview</div><pre class="mermaid-source"><code>A\nB</code></pre></figure><pre><code class="language-mermaid">alpha\nbeta</code></pre></main>',
    );
    const loc = { line: 2, text: "alpha", ranges: [[0, 5]] as [number, number][] };
    expect(locateSearchLine(page, "docs/a.md", loc)).toBeNull();
    revealSearchLine(page, window, "docs/a.md", loc);
    expect(highlights.has("mino-search-line")).toBe(true);
    const hit = highlights.get("mino-search-hit") as { ranges: Range[] };
    expect(hit.ranges[0].toString()).toBe("alpha");
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("callouts when the mermaid fence is already a figure", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    const highlights = installHighlight();
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => boxAt(10);
    setPreviewSource("docs/a.md", '<pre><code class="language-mermaid">alpha\nbeta</code></pre>');
    const page = docOf(
      '<main id="content"><figure class="mermaid-block"><pre class="mermaid-source"><code>alpha\nbeta</code></pre></figure></main>',
    );
    revealSearchLine(page, window, "docs/a.md", { line: 1, text: "beta", ranges: [] });
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("[data-mino-search-callout]")).not.toBeNull();
    if (original) Range.prototype.getBoundingClientRect = original;
    else Reflect.deleteProperty(Range.prototype, "getBoundingClientRect");
  });

  it("callouts when the mapped mermaid block is gone and does not scroll", () => {
    const scrollBy = vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    setPreviewSource("docs/a.md", '<pre><code class="language-mermaid">alpha\nbeta</code></pre>');
    const page = docOf('<main id="content"><p>别的</p></main>');
    revealSearchLine(page, window, "docs/a.md", { line: 1, text: "beta", ranges: [] });
    expect(page.querySelector("[data-mino-search-callout]")?.textContent).toContain("beta");
    expect(scrollBy).not.toHaveBeenCalled();
  });

  it("returns null when reading previewSource throws", () => {
    vi.spyOn(window, "scrollBy").mockImplementation(() => {});
    installHighlight();
    Object.defineProperty(window, "previewSource", {
      configurable: true,
      get() {
        throw new Error("blocked");
      },
    });
    const page = docOf('<main id="content"><p>别的</p></main>');
    expect(revealSearchLine(page, window, "docs/a.md", {
      line: 0, text: "图后的句子", ranges: [],
    })).toBeNull();
    expect(page.querySelector("[data-mino-search-callout]")).toBeNull();
  });
});
