import type { LineLoc } from "./fulltext";

export type SearchLocateRequest = {
  path: string;
  loc: LineLoc;
  nonce: number;
};

export type LocatedLine = {
  line: Range;
  hits: Range[];
};

const SKIP = new Set(["head", "script", "style", "noscript", "template", "svg", "iframe"]);

const BREAK = new Set([
  "br", "p", "div", "li", "tr", "td", "th", "table", "ul", "ol", "dl", "dt",
  "dd", "pre", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "section",
  "article", "header", "footer", "nav", "aside", "main", "figure", "figcaption",
  "hr", "address", "caption", "details", "dialog", "fieldset", "hgroup",
  "legend", "menu", "option", "output", "select", "summary", "textarea",
]);

type RawChar = { node: Text; offset: number; ch: string };

type Unit = {
  ch: string;
  startNode: Text;
  start: number;
  endNode: Text;
  end: number;
};

function isSpace(ch: string): boolean {
  const cp = ch.charCodeAt(0);
  if (
    cp === 0x09 || cp === 0x0a || cp === 0x0b || cp === 0x0c || cp === 0x0d ||
    cp === 0x20 || cp === 0x85 || cp === 0xa0
  ) {
    return true;
  }
  return /\p{Zs}|\p{Zl}|\p{Zp}/u.test(ch);
}

function fields(raw: RawChar[]): { text: string; units: Unit[] } | null {
  let i = 0;
  while (i < raw.length && isSpace(raw[i].ch)) i++;
  if (i >= raw.length) return null;
  const units: Unit[] = [];
  while (i < raw.length) {
    if (isSpace(raw[i].ch)) {
      const start = raw[i];
      let end = raw[i];
      i++;
      while (i < raw.length && isSpace(raw[i].ch)) {
        end = raw[i];
        i++;
      }
      if (i >= raw.length) break;
      units.push({
        ch: " ",
        startNode: start.node,
        start: start.offset,
        endNode: end.node,
        end: end.offset + 1,
      });
      continue;
    }
    const cur = raw[i];
    units.push({
      ch: cur.ch,
      startNode: cur.node,
      start: cur.offset,
      endNode: cur.node,
      end: cur.offset + 1,
    });
    i++;
  }
  if (units.length === 0) return null;
  return { text: units.map((unit) => unit.ch).join(""), units };
}

class LineWalker {
  lines: string[] = [];
  captured: { text: string; units: Unit[] } | null = null;
  private raw: RawChar[] = [];
  private pre = 0;
  private index = 0;

  constructor(private readonly target: number | null = null) {}

  walk(node: Node): void {
    if (this.target !== null && this.captured) return;
    if (node.nodeType === Node.TEXT_NODE) {
      this.text(node as Text);
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) {
      node.childNodes.forEach((child) => this.walk(child));
      return;
    }
    const el = node as Element;
    const name = el.tagName.toLowerCase();
    if (SKIP.has(name)) return;
    const brk = BREAK.has(name);
    if (name === "pre") this.pre++;
    if (brk) this.flush();
    el.childNodes.forEach((child) => this.walk(child));
    if (brk) this.flush();
    if (name === "pre") this.pre--;
  }

  finish(): void {
    this.flush();
  }

  private text(node: Text): void {
    const data = node.data.replaceAll("\u00a0", " ");
    if (this.pre > 0) {
      const parts = data.split("\n");
      let consumed = 0;
      for (let i = 0; i < parts.length; i++) {
        if (i > 0) {
          this.flush();
          consumed += 1;
        }
        this.append(node, consumed, parts[i]);
        consumed += parts[i].length;
      }
      return;
    }
    this.append(node, 0, data);
  }

  private append(node: Text, start: number, value: string): void {
    for (let i = 0; i < value.length; i++) {
      this.raw.push({ node, offset: start + i, ch: value[i] });
    }
  }

  private flush(): void {
    const built = fields(this.raw);
    this.raw = [];
    if (!built) return;
    this.lines.push(built.text);
    if (this.target !== null && this.index === this.target && !this.captured) {
      this.captured = built;
    }
    this.index++;
  }
}

function unitRange(units: Unit[], start: number, end: number): Range {
  const range = units[start].startNode.ownerDocument.createRange();
  range.setStart(units[start].startNode, units[start].start);
  range.setEnd(units[end - 1].endNode, units[end - 1].end);
  return range;
}

export function visibleLines(roots: readonly Node[]): string[] {
  const walker = new LineWalker();
  roots.forEach((node) => walker.walk(node));
  walker.finish();
  return walker.lines;
}

function rootsFor(doc: Document, path: string): Node[] | null {
  if (/\.md$/i.test(path)) {
    const content = doc.querySelector("#content");
    if (!content) return null;
    return Array.from(content.childNodes);
  }
  return [doc.documentElement];
}

export function locateSearchLine(doc: Document, path: string, loc: LineLoc): LocatedLine | null {
  const roots = rootsFor(doc, path);
  if (!roots) return null;
  const walker = new LineWalker(loc.line);
  roots.forEach((node) => walker.walk(node));
  walker.finish();
  const found = walker.captured;
  if (!found || found.text !== loc.text) return null;
  const hits: Range[] = [];
  for (const [start, end] of loc.ranges) {
    if (!Number.isInteger(start) || !Number.isInteger(end)) continue;
    if (start < 0 || end > found.units.length || end <= start) continue;
    hits.push(unitRange(found.units, start, end));
  }
  return { line: unitRange(found.units, 0, found.units.length), hits };
}

export const SEARCH_SCROLL_MARGIN = 44;
export const SEARCH_HIGHLIGHT_MS = 1600;

function highlightCss(doc: Document): string {
  const strength = doc.documentElement.getAttribute("data-theme") === "light" ? 24 : 32;
  return `::highlight(mino-search-line) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) ${strength}%, transparent);
}
::highlight(mino-search-hit) {
  background-color: var(--mino-accent, #4493f8);
  color: var(--mino-bg-canvas, #0d1117);
}`;
}

function assignPriority(highlight: object, priority: number): void {
  if ("priority" in highlight) (highlight as { priority: number }).priority = priority;
}

type HighlightWindow = Window & {
  Highlight?: new (...ranges: Range[]) => object;
  CSS?: { highlights?: { set(name: string, value: unknown): void; delete(name: string): void } };
};

type ElementRealmWindow = Window & {
  HTMLElement: typeof HTMLElement;
  HTMLDetailsElement: typeof HTMLDetailsElement;
};

function isScrollable(el: HTMLElement, win: Window): boolean {
  const overflowY = win.getComputedStyle(el).overflowY;
  if (overflowY !== "auto" && overflowY !== "scroll" && overflowY !== "overlay") return false;
  return el.scrollHeight > el.clientHeight;
}

function scrollRangeIntoView(range: Range, win: Window): void {
  const ancestors: HTMLElement[] = [];
  let node: Node | null = range.startContainer;
  while (node && node !== win.document) {
    if (node instanceof (win as ElementRealmWindow).HTMLElement && isScrollable(node, win)) ancestors.push(node);
    node = node.parentNode;
  }
  for (const el of ancestors) {
    const next = range.getBoundingClientRect();
    el.scrollTop += next.top - el.getBoundingClientRect().top - SEARCH_SCROLL_MARGIN;
  }
  win.scrollBy(0, range.getBoundingClientRect().top - SEARCH_SCROLL_MARGIN);
}

function openDetails(range: Range, win: Window): void {
  let node: Node | null = range.startContainer;
  while (node) {
    if (node instanceof (win as ElementRealmWindow).HTMLDetailsElement) node.open = true;
    node = node.parentNode;
  }
}

function clearSearchHighlight(doc: Document, win: Window): void {
  const api = (win as HighlightWindow).CSS?.highlights;
  api?.delete("mino-search-line");
  api?.delete("mino-search-hit");
  doc.querySelector("style[data-mino-search-highlight]")?.remove();
}

function applySearchHighlight(doc: Document, win: Window, located: LocatedLine): void {
  const host = win as HighlightWindow;
  if (!host.Highlight || !host.CSS?.highlights) return;
  const lineHl = new host.Highlight(located.line);
  const hitHl = new host.Highlight(...located.hits);
  assignPriority(lineHl, 0);
  assignPriority(hitHl, 1);
  host.CSS.highlights.set("mino-search-line", lineHl);
  host.CSS.highlights.set("mino-search-hit", hitHl);
  let style = doc.querySelector("style[data-mino-search-highlight]");
  if (!style) {
    style = doc.createElement("style");
    style.setAttribute("data-mino-search-highlight", "");
    (doc.head ?? doc.documentElement).appendChild(style);
  }
  style.textContent = highlightCss(doc);
}

export function revealSearchLine(
  doc: Document,
  win: Window,
  path: string,
  loc: LineLoc,
): (() => void) | null {
  const located = locateSearchLine(doc, path, loc);
  if (!located) return null;
  openDetails(located.line, win);
  scrollRangeIntoView(located.line, win);
  applySearchHighlight(doc, win, located);
  const timer = win.setTimeout(() => clearSearchHighlight(doc, win), SEARCH_HIGHLIGHT_MS);
  return () => {
    win.clearTimeout(timer);
    clearSearchHighlight(doc, win);
  };
}
