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
    if (start < 0 || end > found.units.length || end <= start) continue;
    hits.push(unitRange(found.units, start, end));
  }
  return { line: unitRange(found.units, 0, found.units.length), hits };
}
