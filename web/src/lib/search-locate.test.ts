import { afterEach, describe, expect, it, vi } from "vitest";
import { locateSearchLine, revealSearchLine, visibleLines } from "./search-locate";

function docOf(html: string): Document {
  return new DOMParser().parseFromString(html, "text/html");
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

describe("revealSearchLine", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
    document.body.replaceChildren();
    delete (window as Window & { Highlight?: unknown }).Highlight;
    delete (window as Window & { CSS?: unknown }).CSS;
  });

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
});
