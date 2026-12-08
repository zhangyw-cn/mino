import { describe, expect, it } from "vitest";
import { locateSearchLine, visibleLines } from "./search-locate";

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
});
