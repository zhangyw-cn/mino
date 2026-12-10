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
  HTMLDialogElement: typeof HTMLDialogElement;
};

function ancestorElements(start: Node): Element[] {
  const out: Element[] = [];
  let node: Node | null = start.nodeType === Node.ELEMENT_NODE ? start : start.parentElement;
  while (node && node.nodeType === Node.ELEMENT_NODE) {
    out.push(node as Element);
    const parent = node.parentNode;
    if (!parent || parent.nodeType === Node.DOCUMENT_NODE || parent.nodeType === Node.DOCUMENT_FRAGMENT_NODE) break;
    node = parent;
  }
  return out;
}

function opacityZero(value: string): boolean {
  return value !== "" && Number(value) === 0;
}

function isCalloutElement(el: Element, win: Window): boolean {
  const realm = win as ElementRealmWindow;
  if (el instanceof realm.HTMLDialogElement && !el.open) return true;
  if (el.hasAttribute("popover")) {
    try {
      if (!el.matches(":popover-open")) return true;
    } catch {
      return true;
    }
  }
  if (el.hasAttribute("hidden")) return true;
  const style = win.getComputedStyle(el);
  if (style.display === "none") return true;
  if (style.contentVisibility === "hidden") return true;
  if (style.visibility === "collapse" && el.getBoundingClientRect().height === 0) return true;
  return false;
}

type LineKind = "callout" | "reveal" | "visible";

function clipsElement(style: CSSStyleDeclaration): boolean {
  const axis = (value: string) => value === "hidden" || value === "clip";
  // jsdom leaves the overflow shorthand unexpanded, so overflowX/Y stay empty.
  return axis(style.overflowX) || axis(style.overflowY) || axis(style.overflow)
    || (!!style.clip && style.clip !== "auto")
    || (!!style.clipPath && style.clipPath !== "none");
}

function hasLayoutBox(range: Range): boolean {
  return Array.from(range.getClientRects()).some((rect) => rect.width > 0 || rect.height > 0);
}

function clippedBy(el: Element, range: Range, win: Window): boolean {
  const style = win.getComputedStyle(el);
  if (!clipsElement(style) || !hasLayoutBox(range)) return false;
  const box = el.getBoundingClientRect();
  return Array.from(range.getClientRects()).every((rect) => !(rect.width > 0 && rect.height > 0 && positiveArea(rect, box)));
}

function revealReason(el: Element, range: Range, win: Window): "visibility" | "opacity" | "clip" | null {
  const style = win.getComputedStyle(el);
  if (style.visibility === "hidden") return "visibility";
  if (style.visibility === "collapse" && el.getBoundingClientRect().height > 0) return "visibility";
  if (opacityZero(style.opacity)) return "opacity";
  if (clippedBy(el, range, win)) return "clip";
  return null;
}

function classifyLine(range: Range, win: Window): LineKind {
  const list = ancestorElements(range.startContainer);
  for (const el of list) {
    if (isCalloutElement(el, win)) return "callout";
  }
  for (const el of list) {
    if (revealReason(el, range, win)) return "reveal";
  }
  return "visible";
}

const CALLOUT_STYLE = [
  "position:fixed",
  "top:12px",
  "left:16px",
  "right:16px",
  "z-index:2147483646",
  "pointer-events:none",
  "box-sizing:border-box",
  "padding:10px 12px",
  "background:var(--mino-bg-overlay, #151b23)",
  "border:1px solid var(--mino-border, #3d444d)",
  "border-radius:var(--mino-radius-control, 6px)",
  "box-shadow:var(--mino-shadow-overlay, 0 8px 24px rgb(1 4 9 / 40%))",
  "color:var(--mino-fg, #e6edf3)",
  "font-size:var(--mino-text-prose, 16px)",
  "line-height:var(--mino-leading-prose, 1.6)",
].join(";");

function usableRanges(text: string, ranges: [number, number][]): [number, number][] {
  const sorted = ranges
    .filter(([start, end]) => Number.isInteger(start) && Number.isInteger(end) && start >= 0 && end > start && end <= text.length)
    .sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const kept: [number, number][] = [];
  let covered = 0;
  for (const range of sorted) {
    if (range[0] < covered) continue;
    kept.push(range);
    covered = range[1];
  }
  return kept;
}

function buildCallout(doc: Document, loc: LineLoc): HTMLElement {
  const root = doc.createElement("div");
  root.setAttribute("data-mino-search-callout", "");
  root.setAttribute("style", CALLOUT_STYLE);
  const kicker = doc.createElement("div");
  kicker.setAttribute("data-mino-search-callout-kicker", "");
  kicker.setAttribute("style", "margin:0 0 6px;font-size:var(--mino-text-caption, 11px);color:var(--mino-fg-muted, #9198a1)");
  kicker.textContent = "此行在页面上不可见";
  const line = doc.createElement("div");
  line.setAttribute("data-mino-search-callout-line", "");
  const strength = doc.documentElement.getAttribute("data-theme") === "light" ? 24 : 32;
  line.setAttribute(
    "style",
    `border-radius:2px;background:color-mix(in srgb, var(--mino-accent, #4493f8) ${strength}%, transparent)`,
  );
  let cursor = 0;
  for (const [start, end] of usableRanges(loc.text, loc.ranges)) {
    if (start > cursor) line.appendChild(doc.createTextNode(loc.text.slice(cursor, start)));
    const hit = doc.createElement("span");
    hit.setAttribute("data-mino-search-callout-hit", "");
    hit.setAttribute(
      "style",
      "border-radius:2px;padding:0 2px;background:var(--mino-accent, #4493f8);color:var(--mino-bg-canvas, #0d1117)",
    );
    hit.textContent = loc.text.slice(start, end);
    line.appendChild(hit);
    cursor = end;
  }
  if (cursor < loc.text.length) line.appendChild(doc.createTextNode(loc.text.slice(cursor)));
  root.append(kicker, line);
  return root;
}

function calloutAnchor(range: Range, win: Window): HTMLElement | null {
  const HTMLElementCtor = (win as ElementRealmWindow).HTMLElement;
  for (const el of ancestorElements(range.startContainer)) {
    if (!(el instanceof HTMLElementCtor)) continue;
    const tag = el.tagName;
    if (tag === "HTML" || tag === "BODY") continue;
    const box = el.getBoundingClientRect();
    if (!(box.width > 0 && box.height > 0)) continue;
    const style = win.getComputedStyle(el);
    if (style.display === "none") continue;
    if (style.visibility === "hidden" || style.visibility === "collapse") continue;
    if (opacityZero(style.opacity)) continue;
    return el;
  }
  return null;
}

type StylePatch = { element: HTMLElement; prop: string; previous: string };

function remember(patches: StylePatch[], el: HTMLElement, prop: string, value: string): void {
  if (patches.some((patch) => patch.element === el && patch.prop === prop)) return;
  patches.push({ element: el, prop, previous: el.style.getPropertyValue(prop) });
  el.style.setProperty(prop, value);
}

function applyReveal(range: Range, win: Window): StylePatch[] {
  const patches: StylePatch[] = [];
  const HTMLElementCtor = (win as ElementRealmWindow).HTMLElement;
  for (const el of ancestorElements(range.startContainer)) {
    if (!(el instanceof HTMLElementCtor)) continue;
    const reason = revealReason(el, range, win);
    if (reason === "visibility") remember(patches, el, "visibility", "visible");
    if (reason === "opacity") remember(patches, el, "opacity", "1");
    if (reason === "clip") {
      remember(patches, el, "overflow", "visible");
      remember(patches, el, "clip", "auto");
      remember(patches, el, "clip-path", "none");
    }
  }
  return patches;
}

function restorePatches(patches: StylePatch[]): void {
  for (const patch of patches) {
    if (!patch.element.isConnected) continue;
    if (patch.previous) patch.element.style.setProperty(patch.prop, patch.previous);
    else patch.element.style.removeProperty(patch.prop);
  }
}

function positiveArea(a: DOMRect, b: DOMRect): boolean {
  const width = Math.min(a.right, b.right) - Math.max(a.left, b.left);
  const height = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
  return width > 0 && height > 0;
}

function intersectsViewport(range: Range, win: Window): boolean {
  const view = {
    left: 0, top: 0, right: win.innerWidth, bottom: win.innerHeight,
  } as DOMRect;
  return Array.from(range.getClientRects()).some((rect) => rect.width > 0 && rect.height > 0 && positiveArea(rect, view));
}

function importantVisibilityHides(el: Element, win: Window): boolean {
  const HTMLElementCtor = (win as ElementRealmWindow).HTMLElement;
  if (el instanceof HTMLElementCtor && el.style.getPropertyPriority("visibility") === "important") return false;
  const sheets = el.ownerDocument?.styleSheets;
  if (!sheets) return false;
  let hides = false;
  let shows = false;
  for (const sheet of Array.from(sheets)) {
    let rules: CSSRuleList;
    try {
      rules = sheet.cssRules;
    } catch {
      continue;
    }
    for (const rule of Array.from(rules)) {
      const styleRule = rule as CSSStyleRule;
      const style = styleRule.style;
      const selector = styleRule.selectorText;
      if (!style || !selector || style.getPropertyPriority("visibility") !== "important") continue;
      const value = style.getPropertyValue("visibility");
      if (value !== "hidden" && value !== "collapse" && value !== "visible") continue;
      try {
        if (!el.matches(selector)) continue;
      } catch {
        continue;
      }
      if (value === "visible") shows = true;
      else hides = true;
    }
  }
  return hides && !shows;
}

function stillObscured(range: Range, win: Window): boolean {
  for (const el of ancestorElements(range.startContainer)) {
    const style = win.getComputedStyle(el);
    if (style.visibility === "hidden" || style.visibility === "collapse") return true;
    if (opacityZero(style.opacity)) return true;
    if (style.display === "none") return true;
    // jsdom lets a normal inline value replace an author !important rule.
    if (importantVisibilityHides(el, win)) return true;
  }
  return !intersectsViewport(range, win);
}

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
  const patches: StylePatch[] = [];
  let timer: ReturnType<Window["setTimeout"]> | null = null;
  const cleanup = () => {
    if (timer !== null) {
      win.clearTimeout(timer);
      timer = null;
    }
    restorePatches(patches);
    patches.length = 0;
    clearSearchHighlight(doc, win);
    doc.querySelector("[data-mino-search-callout]")?.remove();
  };
  try {
    openDetails(located.line, win);
    let kind: LineKind = "visible";
    try {
      kind = classifyLine(located.line, win);
    } catch {
      kind = "visible";
    }
    if (kind === "callout") {
      const anchor = calloutAnchor(located.line, win);
      if (anchor) {
        const anchorRange = doc.createRange();
        anchorRange.selectNode(anchor);
        scrollRangeIntoView(anchorRange, win);
      }
      doc.documentElement.appendChild(buildCallout(doc, loc));
      timer = win.setTimeout(cleanup, SEARCH_HIGHLIGHT_MS);
      return cleanup;
    }
    if (kind === "reveal") {
      patches.push(...applyReveal(located.line, win));
      scrollRangeIntoView(located.line, win);
      if (stillObscured(located.line, win)) {
        restorePatches(patches);
        patches.length = 0;
        const anchor = calloutAnchor(located.line, win);
        if (anchor) {
          const anchorRange = doc.createRange();
          anchorRange.selectNode(anchor);
          scrollRangeIntoView(anchorRange, win);
        }
        doc.documentElement.appendChild(buildCallout(doc, loc));
        timer = win.setTimeout(cleanup, SEARCH_HIGHLIGHT_MS);
        return cleanup;
      }
    } else {
      scrollRangeIntoView(located.line, win);
    }
    applySearchHighlight(doc, win, located);
    timer = win.setTimeout(cleanup, SEARCH_HIGHLIGHT_MS);
    return cleanup;
  } catch {
    cleanup();
    return null;
  }
}
