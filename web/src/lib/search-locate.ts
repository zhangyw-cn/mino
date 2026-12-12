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

  constructor(
    private readonly target: number | null = null,
    private readonly skip?: (el: Element) => boolean,
    private readonly onLine?: (units: Unit[], index: number) => void,
  ) {}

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
    if (this.skip?.(el)) {
      if (BREAK.has(name)) this.flush();
      return;
    }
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
    this.onLine?.(built.units, this.index);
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

function hitRanges(units: Unit[], ranges: [number, number][]): Range[] {
  const hits: Range[] = [];
  for (const [start, end] of ranges) {
    if (!Number.isInteger(start) || !Number.isInteger(end)) continue;
    if (start < 0 || end > units.length || end <= start) continue;
    hits.push(unitRange(units, start, end));
  }
  return hits;
}

export function locateSearchLine(doc: Document, path: string, loc: LineLoc): LocatedLine | null {
  const roots = rootsFor(doc, path);
  if (!roots) return null;
  const found = runWalker(roots, loc.line).captured;
  if (!found || found.text !== loc.text) return null;
  return locatedFrom(found.units, loc);
}

type Place =
  | { kind: "prose"; index: number }
  | { kind: "inline-math"; index: number }
  | { kind: "inline-math-only"; n: number }
  | { kind: "mermaid" | "math"; n: number; k: number };

function readPreviewSource(win: Window, path: string): string | null {
  try {
    const value = (win as Window & { previewSource?: { path?: unknown; html?: unknown } }).previewSource;
    if (!value || value.path !== path || typeof value.html !== "string") return null;
    return value.html;
  } catch {
    return null;
  }
}

function sourceRoots(html: string): { doc: Document; roots: Node[] } {
  const doc = new DOMParser().parseFromString(`<body>${html}</body>`, "text/html");
  return { doc, roots: Array.from(doc.body.childNodes) };
}

function skipReplacedBlock(el: Element): boolean {
  if (el.classList.contains("math-inline") || el.classList.contains("math-display")) return true;
  if (el.classList.contains("mermaid-block")) return true;
  return el.tagName === "PRE" && !!el.querySelector("code.language-mermaid");
}

function skipShiftBlock(el: Element): boolean {
  if (el.classList.contains("math-inline")) return false;
  return skipReplacedBlock(el);
}

function runWalker(
  roots: Node[],
  target: number | null,
  skip?: (el: Element) => boolean,
  onLine?: (units: Unit[], index: number) => void,
) {
  const walker = new LineWalker(target, skip, onLine);
  roots.forEach((node) => walker.walk(node));
  walker.finish();
  return walker;
}

function lineHolding(units: Unit[], node: Node, offset: number): boolean {
  const first = units[0];
  return first !== undefined && first.startNode === node && first.start === offset;
}

function placeLine(html: string, loc: LineLoc): Place | null {
  const { doc, roots } = sourceRoots(html);
  const found = runWalker(roots, loc.line);
  if (!found.captured || found.captured.text !== loc.text) return null;
  const origin = found.captured.units[0];
  const mathStart = found.captured.units.find((unit) =>
    unit.startNode.parentElement?.closest(".math-inline, .math-display"),
  )?.startNode ?? origin.startNode;
  const host = mathStart.parentElement;
  const math = host?.closest(".math-inline, .math-display") ?? null;
  if (math?.classList.contains("math-inline")) {
    // 公式在这一行的某个文字节点上，跳过 span 之后对不上那个节点。
    // 用包住该公式的父元素：留下来的行里有字落在这个父元素中，就是这一行。
    const block = math.parentElement;
    let index = -1;
    runWalker(roots, null, skipReplacedBlock, (units, i) => {
      if (block && units.some((unit) => block.contains(unit.startNode))) index = i;
    });
    if (index >= 0) return { kind: "inline-math", index };
    const n = [...doc.querySelectorAll(".math-inline")].indexOf(math);
    return n < 0 ? null : { kind: "inline-math-only", n };
  }
  if (math?.classList.contains("math-display")) {
    const blocks = [...doc.querySelectorAll(".math-display")];
    const n = blocks.indexOf(math);
    let k = -1;
    runWalker([math], null, undefined, (units, i) => {
      if (lineHolding(units, origin.startNode, origin.start)) k = i;
    });
    return n < 0 || k < 0 ? null : { kind: "math", n, k };
  }
  const pre = host?.closest("pre") ?? null;
  if (pre?.querySelector("code.language-mermaid")) {
    const blocks = [...doc.querySelectorAll("pre")].filter((el) => el.querySelector("code.language-mermaid"));
    const n = blocks.indexOf(pre);
    let k = -1;
    runWalker([pre], null, undefined, (units, i) => {
      if (lineHolding(units, origin.startNode, origin.start)) k = i;
    });
    return n < 0 || k < 0 ? null : { kind: "mermaid", n, k };
  }
  let index = -1;
  runWalker(roots, null, skipReplacedBlock, (units, i) => {
    if (lineHolding(units, origin.startNode, origin.start)) index = i;
  });
  return index < 0 ? null : { kind: "prose", index };
}

function mermaidBlocks(root: ParentNode): Element[] {
  const blocks: Element[] = [];
  root.querySelectorAll("pre, figure.mermaid-block").forEach((el) => {
    if (el.closest("figure.mermaid-block") && el.tagName === "PRE") return;
    if (el.classList.contains("mermaid-block")) blocks.push(el);
    else if (el.querySelector("code.language-mermaid")) blocks.push(el);
  });
  return blocks;
}

function locatedFrom(units: Unit[], loc: LineLoc): LocatedLine {
  return {
    line: unitRange(units, 0, units.length),
    hits: hitRanges(units, loc.ranges),
  };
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

function axisClips(value: string): boolean {
  return value === "hidden" || value === "clip";
}

function axisScrolls(value: string): boolean {
  return value === "auto" || value === "scroll" || value === "overlay";
}

function clipsElement(style: CSSStyleDeclaration): boolean {
  // jsdom leaves the overflow shorthand unexpanded, so overflowX/Y stay empty.
  return axisClips(style.overflowX) || axisClips(style.overflowY) || axisClips(style.overflow)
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

type RevealFix = "visibility" | "opacity" | "clip";

function revealFixes(el: Element, range: Range, win: Window): RevealFix[] {
  const style = win.getComputedStyle(el);
  const fixes: RevealFix[] = [];
  if (style.visibility === "hidden") fixes.push("visibility");
  else if (style.visibility === "collapse" && el.getBoundingClientRect().height > 0) fixes.push("visibility");
  if (opacityZero(style.opacity)) fixes.push("opacity");
  if (clippedBy(el, range, win)) fixes.push("clip");
  return fixes;
}

function classifyLine(range: Range, win: Window): LineKind {
  const list = ancestorElements(range.startContainer);
  for (const el of list) {
    if (isCalloutElement(el, win)) return "callout";
  }
  for (const el of list) {
    if (revealFixes(el, range, win).length > 0) return "reveal";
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

function clippingAxes(style: CSSStyleDeclaration): { x: boolean; y: boolean } {
  const x = style.overflowX;
  const y = style.overflowY;
  // jsdom often leaves both axes empty and stores hidden/clip on the shorthand.
  if (x === "" && y === "" && axisClips(style.overflow)) return { x: true, y: true };
  return { x: axisClips(x), y: axisClips(y) };
}

function scrollAxisBy(el: HTMLElement, range: Range, axis: "x" | "y"): void {
  const next = range.getBoundingClientRect();
  const box = el.getBoundingClientRect();
  if (axis === "x") el.scrollLeft += next.left - box.left - SEARCH_SCROLL_MARGIN;
  else el.scrollTop += next.top - box.top - SEARCH_SCROLL_MARGIN;
}

type ScrollPatch = { element: HTMLElement; left: number; top: number };

function rememberScroll(scrolls: ScrollPatch[], el: HTMLElement): void {
  if (scrolls.some((patch) => patch.element === el)) return;
  scrolls.push({ element: el, left: el.scrollLeft, top: el.scrollTop });
}

function restoreScrolls(scrolls: ScrollPatch[]): void {
  for (const patch of scrolls) {
    if (!patch.element.isConnected) continue;
    patch.element.scrollLeft = patch.left;
    patch.element.scrollTop = patch.top;
  }
}

function axisMisses(el: Element, range: Range, axis: "x" | "y"): boolean {
  const box = el.getBoundingClientRect();
  return !Array.from(range.getClientRects()).some((rect) => {
    if (!(rect.width > 0 && rect.height > 0)) return false;
    if (axis === "x") return Math.min(rect.right, box.right) - Math.max(rect.left, box.left) > 0;
    return Math.min(rect.bottom, box.bottom) - Math.max(rect.top, box.top) > 0;
  });
}

function missesBorderBox(el: Element, range: Range): boolean {
  const box = el.getBoundingClientRect();
  return !Array.from(range.getClientRects()).some((rect) => rect.width > 0 && rect.height > 0 && positiveArea(rect, box));
}

function openOverflow(patches: StylePatch[], el: HTMLElement, style: CSSStyleDeclaration, axes: { x: boolean; y: boolean }): void {
  const longhandX = el.style.getPropertyValue("overflow-x");
  const longhandY = el.style.getPropertyValue("overflow-y");
  // Writing the overflow shorthand replaces both longhands, and removing
  // that shorthand deletes them. Differing axes are restored from the longhands.
  if (longhandX !== "" || longhandY !== "") {
    if (axes.x && !axisScrolls(longhandX)) remember(patches, el, "overflow-x", "visible");
    if (axes.y && !axisScrolls(longhandY)) remember(patches, el, "overflow-y", "visible");
    return;
  }
  const shorthand = el.style.getPropertyValue("overflow");
  const keepScroll = axisScrolls(style.overflowX) || axisScrolls(style.overflowY);
  if (axisClips(shorthand) && !keepScroll) {
    remember(patches, el, "overflow", "visible");
    return;
  }
  if (axes.x && !axisScrolls(style.overflowX)) remember(patches, el, "overflow-x", "visible");
  if (axes.y && !axisScrolls(style.overflowY)) remember(patches, el, "overflow-y", "visible");
}

// A specified visible axis computes to auto when the other axis is neither visible nor clip.
function relaxClip(
  patches: StylePatch[],
  scrolls: ScrollPatch[],
  el: HTMLElement,
  range: Range,
  win: Window,
  scrolledY: Set<HTMLElement>,
): boolean {
  const style = win.getComputedStyle(el);
  const axes = clippingAxes(style);
  openOverflow(patches, el, style, axes);
  remember(patches, el, "clip", "auto");
  remember(patches, el, "clip-path", "none");

  const after = win.getComputedStyle(el);
  const pairedX = axes.x && axisScrolls(after.overflowX) && axisMisses(el, range, "x");
  const pairedY = axes.y && axisScrolls(after.overflowY) && axisMisses(el, range, "y");
  const scrollX = pairedX && el.scrollWidth > el.clientWidth;
  const scrollY = pairedY && el.scrollHeight > el.clientHeight;
  if (scrollX || scrollY) rememberScroll(scrolls, el);
  if (scrollX) scrollAxisBy(el, range, "x");
  if (scrollY) {
    scrollAxisBy(el, range, "y");
    scrolledY.add(el);
  }
  return pairedX || pairedY;
}

function applyReveal(
  range: Range,
  win: Window,
  scrolledY: Set<HTMLElement>,
  scrolls: ScrollPatch[],
): { patches: StylePatch[]; paired: HTMLElement[]; relaxed: HTMLElement[] } {
  const patches: StylePatch[] = [];
  const paired: HTMLElement[] = [];
  const relaxed: HTMLElement[] = [];
  const HTMLElementCtor = (win as ElementRealmWindow).HTMLElement;
  for (const el of ancestorElements(range.startContainer)) {
    if (!(el instanceof HTMLElementCtor)) continue;
    const fixes = revealFixes(el, range, win);
    if (fixes.includes("visibility")) remember(patches, el, "visibility", "visible");
    if (fixes.includes("opacity")) remember(patches, el, "opacity", "1");
    if (!fixes.includes("clip")) continue;
    relaxed.push(el);
    if (relaxClip(patches, scrolls, el, range, win, scrolledY)) paired.push(el);
  }
  return { patches, paired, relaxed };
}

function openedClipStillHides(el: HTMLElement, range: Range, win: Window): boolean {
  if (!missesBorderBox(el, range)) return false;
  const style = win.getComputedStyle(el);
  const axes = clippingAxes(style);
  // Visible overflow and clip-path none may paint outside the border box.
  if (!axes.x && !axes.y && style.clip === "auto" && style.clipPath === "none") return false;
  return axes.x || axes.y || style.clip !== "auto" || style.clipPath !== "none";
}

function restorePatches(patches: StylePatch[], hold?: (patch: StylePatch) => boolean): void {
  for (let i = patches.length - 1; i >= 0; i--) {
    const patch = patches[i];
    if (hold?.(patch)) continue;
    if (patch.element.isConnected) {
      if (patch.previous) patch.element.style.setProperty(patch.prop, patch.previous);
      else patch.element.style.removeProperty(patch.prop);
    }
    patches.splice(i, 1);
  }
}

function patchClampsScroll(patch: StylePatch, scrolls: ScrollPatch[]): boolean {
  if (patch.prop !== "overflow" && patch.prop !== "overflow-x" && patch.prop !== "overflow-y") return false;
  if (patch.previous !== "hidden" && patch.previous !== "clip" && patch.previous !== "") return false;
  const saved = scrolls.find((item) => item.element === patch.element);
  if (!saved) return false;
  if (patch.prop === "overflow-y") return patch.element.scrollTop !== saved.top;
  if (patch.prop === "overflow-x") return patch.element.scrollLeft !== saved.left;
  return patch.element.scrollLeft !== saved.left || patch.element.scrollTop !== saved.top;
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

function stillObscured(range: Range, win: Window): boolean {
  for (const el of ancestorElements(range.startContainer)) {
    const style = win.getComputedStyle(el);
    if (style.visibility === "hidden" || style.visibility === "collapse") return true;
    if (opacityZero(style.opacity)) return true;
    if (style.display === "none") return true;
  }
  return !intersectsViewport(range, win);
}

function isScrollable(el: HTMLElement, win: Window): boolean {
  const overflowY = win.getComputedStyle(el).overflowY;
  if (overflowY !== "auto" && overflowY !== "scroll" && overflowY !== "overlay") return false;
  return el.scrollHeight > el.clientHeight;
}

function scrollRangeIntoView(range: Range, win: Window, skipY?: Set<HTMLElement>): void {
  const ancestors: HTMLElement[] = [];
  let node: Node | null = range.startContainer;
  while (node && node !== win.document) {
    if (node instanceof (win as ElementRealmWindow).HTMLElement && isScrollable(node, win)) ancestors.push(node);
    node = node.parentNode;
  }
  for (const el of ancestors) {
    if (skipY?.has(el)) continue;
    const next = range.getBoundingClientRect();
    el.scrollTop += next.top - el.getBoundingClientRect().top - SEARCH_SCROLL_MARGIN;
  }
  win.scrollBy(0, range.getBoundingClientRect().top - SEARCH_SCROLL_MARGIN);
}

const MERMAID_WATCH_MARGIN = 400;

function elementBefore(range: Range, el: Element): boolean {
  if (!range.startContainer.isConnected || !el.isConnected) return false;
  const pos = range.startContainer.compareDocumentPosition(el);
  return (pos & Node.DOCUMENT_POSITION_PRECEDING) !== 0
    && (pos & Node.DOCUMENT_POSITION_CONTAINS) === 0;
}

function intersectsExpandedViewport(el: Element, win: Window): boolean {
  const box = el.getBoundingClientRect();
  const margin = MERMAID_WATCH_MARGIN;
  const width = Math.min(box.right, win.innerWidth + margin) - Math.max(box.left, -margin);
  const height = Math.min(box.bottom, win.innerHeight + margin) - Math.max(box.top, -margin);
  return width > 0 && height > 0;
}

function ordinaryCode(el: Element): boolean {
  if (el.tagName !== "CODE") return false;
  const pre = el.parentElement;
  if (!pre || pre.tagName !== "PRE") return false;
  if (el.classList.contains("language-mermaid")) return false;
  if (el.closest("pre.mermaid-source")) return false;
  return true;
}

function enhanceSettled(doc: Document, range: Range, win: Window): boolean {
  for (const el of doc.querySelectorAll(".math-inline, .math-display")) {
    if (!elementBefore(range, el)) continue;
    if (el.classList.contains("render-error")) continue;
    if (el.querySelector(".katex")) continue;
    return false;
  }
  for (const el of doc.querySelectorAll("pre code")) {
    if (!ordinaryCode(el) || !elementBefore(range, el)) continue;
    if (el.classList.contains("hljs") || el.classList.contains("render-error")) continue;
    return false;
  }
  for (const el of doc.querySelectorAll("pre code.language-mermaid")) {
    const pre = el.parentElement;
    if (!pre || !elementBefore(range, pre)) continue;
    if (!intersectsExpandedViewport(pre, win)) continue;
    return false;
  }
  return true;
}

function stickRoot(doc: Document, path: string): Element {
  if (/\.md$/i.test(path)) return doc.querySelector("#content") ?? doc.documentElement;
  return doc.documentElement;
}

function blockIndex(blocks: Element[], origin: Element | null): number {
  if (!origin) return -1;
  return blocks.findIndex((block) => block === origin || block.contains(origin));
}

type StickSlot =
  | { kind: "mermaid"; n: number }
  | { kind: "math"; selector: ".math-display" | ".math-inline"; n: number };

function boundaryInside(node: Node, math: Element): boolean {
  const el = node.nodeType === Node.ELEMENT_NODE ? (node as Element) : node.parentElement;
  return !!el && (el === math || math.contains(el));
}

function stickSlot(range: Range, origin: Element | null): StickSlot | null {
  const pre = origin?.closest("pre") ?? null;
  if (pre?.querySelector("code.language-mermaid")) {
    const n = blockIndex(mermaidBlocks(pre.ownerDocument), pre);
    return n < 0 ? null : { kind: "mermaid", n };
  }
  const math = origin?.closest(".math-inline, .math-display") ?? null;
  if (!math) return null;
  if (!boundaryInside(range.startContainer, math) || !boundaryInside(range.endContainer, math)) return null;
  const selector = math.classList.contains("math-display") ? ".math-display" : ".math-inline";
  const n = [...math.ownerDocument.querySelectorAll(selector)].indexOf(math);
  return n < 0 ? null : { kind: "math", selector, n };
}

function replacedBlock(doc: Document, slot: StickSlot | null): Element | null {
  if (!slot) return null;
  if (slot.kind === "mermaid") {
    const block = mermaidBlocks(doc)[slot.n] ?? null;
    return block?.classList.contains("mermaid-block") ? block : null;
  }
  const block = doc.querySelectorAll(slot.selector).item(slot.n);
  if (!block) return null;
  if (block.querySelector(".katex") || block.classList.contains("render-error")) return block;
  return null;
}

function installStick(
  range: Range,
  win: Window,
  doc: Document,
  path: string,
  onReplaced: (block: Element) => void,
): () => void {
  const Ctor = (win as Window & { ResizeObserver?: typeof ResizeObserver }).ResizeObserver;
  if (typeof Ctor !== "function") return () => {};
  const start = range.startContainer;
  const origin = start.nodeType === Node.ELEMENT_NODE ? (start as Element) : start.parentElement;
  const slot = stickSlot(range, origin);
  let stopped = false;
  const stop = () => {
    if (stopped) return;
    stopped = true;
    observer.disconnect();
  };
  const observer = new Ctor(() => {
    if (stopped) return;
    try {
      // replaceWith 之后 Range 边界会落到仍连接的父节点上，记下的元素才表示这一行已离开文档。
      if (!range.startContainer.isConnected || (origin !== null && !origin.isConnected)) {
        stop();
        const block = replacedBlock(doc, slot);
        if (block) onReplaced(block);
        return;
      }
      // 公式原地渲染，元素还连着。序号上出现 .katex 或 render-error 就改出提示条，不能先被 enhanceSettled 卸掉。
      if (slot?.kind === "math") {
        const block = replacedBlock(doc, slot);
        if (block) {
          stop();
          onReplaced(block);
          return;
        }
      }
      if (range.getBoundingClientRect().top !== SEARCH_SCROLL_MARGIN) {
        scrollRangeIntoView(range, win);
      }
      if (enhanceSettled(doc, range, win)) stop();
    } catch {
      stop();
    }
  });
  observer.observe(stickRoot(doc, path));
  try {
    if (enhanceSettled(doc, range, win)) stop();
  } catch (err) {
    stop();
    throw err;
  }
  return stop;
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
  const patches: StylePatch[] = [];
  const scrolls: ScrollPatch[] = [];
  let retainScroll = false;
  let releaseStick = () => {};
  let timer: ReturnType<Window["setTimeout"]> | null = null;
  const dismiss = () => {
    if (timer !== null) {
      win.clearTimeout(timer);
      timer = null;
    }
    const hold = (patch: StylePatch) => retainScroll && patchClampsScroll(patch, scrolls);
    if (!retainScroll) restoreScrolls(scrolls);
    restorePatches(patches, hold);
    if (!patches.some((patch) => hold(patch))) {
      scrolls.length = 0;
    }
    clearSearchHighlight(doc, win);
    doc.querySelector("[data-mino-search-callout]")?.remove();
  };
  const cleanup = () => {
    retainScroll = false;
    dismiss();
    restoreScrolls(scrolls);
    scrolls.length = 0;
    restorePatches(patches);
    releaseStick();
    releaseStick = () => {};
  };
  function resolveLocated(): LocatedLine | { callout: Element | null } | null {
    const direct = locateSearchLine(doc, path, loc);
    if (direct) {
      // 换成图之后 pre.mermaid-source 仍带着原文，严格定位会对上第 k 行。
      // 这一行不高亮，改出提示条，并且不再读 previewSource。
      const node = direct.line.startContainer;
      const el = node.nodeType === Node.ELEMENT_NODE ? (node as Element) : node.parentElement;
      const figure = el?.closest("pre.mermaid-source")?.closest("figure.mermaid-block") ?? null;
      if (figure) return { callout: figure };
      return direct;
    }
    const html = readPreviewSource(win, path);
    if (html === null) return null;
    const place = placeLine(html, loc);
    if (!place) return null;
    if (place.kind === "inline-math-only") {
      const formula = doc.querySelectorAll(".math-inline")[place.n] ?? null;
      if (!formula) return { callout: null };
      if (formula.querySelector(".katex") || formula.classList.contains("render-error")) {
        return { callout: formula.parentElement ?? formula };
      }
      const onlyRoots = rootsFor(doc, path);
      if (!onlyRoots) return null;
      let index = -1;
      runWalker(onlyRoots, null, skipShiftBlock, (units, i) => {
        if (units.some((unit) => formula.contains(unit.startNode))) index = i;
      });
      if (index < 0) return null;
      const onlyLine = runWalker(onlyRoots, index, skipShiftBlock);
      if (!onlyLine.captured || onlyLine.captured.text !== loc.text) return null;
      return locatedFrom(onlyLine.captured.units, loc);
    }
    const roots = rootsFor(doc, path);
    if (!roots) return null;
    if (place.kind === "inline-math") {
      const found = runWalker(roots, place.index, skipShiftBlock);
      if (!found.captured) return null;
      if (found.captured.text === loc.text) return locatedFrom(found.captured.units, loc);
      const anchor = found.captured.units[0].startNode.parentElement;
      return { callout: anchor };
    }
    if (place.kind === "prose") {
      const found = runWalker(roots, place.index, skipReplacedBlock);
      if (!found.captured || found.captured.text !== loc.text) return null;
      return locatedFrom(found.captured.units, loc);
    }
    const blocks = place.kind === "mermaid"
      ? mermaidBlocks(doc)
      : [...doc.querySelectorAll(".math-display")];
    const block = blocks[place.n] ?? null;
    if (!block) return { callout: null };
    const replaced = block.classList.contains("mermaid-block")
      || !!block.querySelector(".katex")
      || block.classList.contains("render-error");
    if (replaced) return { callout: block };
    const found = runWalker([block], place.k);
    if (!found.captured || found.captured.text !== loc.text) return null;
    return locatedFrom(found.captured.units, loc);
  }
  const resolved = resolveLocated();
  if (!resolved) return null;
  if ("callout" in resolved) {
    try {
      const anchor = resolved.callout;
      if (anchor) {
        const anchorRange = doc.createRange();
        anchorRange.selectNode(anchor);
        scrollRangeIntoView(anchorRange, win);
      }
      doc.documentElement.appendChild(buildCallout(doc, loc));
      timer = win.setTimeout(cleanup, SEARCH_HIGHLIGHT_MS);
      return cleanup;
    } catch {
      cleanup();
      return null;
    }
  }
  const located = resolved;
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
      const scrolledY = new Set<HTMLElement>();
      const applied = applyReveal(located.line, win, scrolledY, scrolls);
      patches.push(...applied.patches);
      scrollRangeIntoView(located.line, win, scrolledY);
      const pairedStillClipped = applied.paired.some((el) => missesBorderBox(el, located.line));
      const clipStillHides = applied.relaxed.some((el) => openedClipStillHides(el, located.line, win));
      if (stillObscured(located.line, win) || pairedStillClipped || clipStillHides) {
        restoreScrolls(scrolls);
        scrolls.length = 0;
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
    retainScroll = true;
    releaseStick = installStick(located.line, win, doc, path, (block) => {
      clearSearchHighlight(doc, win);
      if (timer !== null) win.clearTimeout(timer);
      const anchorRange = doc.createRange();
      anchorRange.selectNode(block);
      try {
        scrollRangeIntoView(anchorRange, win);
      } catch {
        /* 滚动失败也留下提示条 */
      }
      doc.querySelector("[data-mino-search-callout]")?.remove();
      doc.documentElement.appendChild(buildCallout(doc, loc));
      timer = win.setTimeout(dismiss, SEARCH_HIGHLIGHT_MS);
    });
    timer = win.setTimeout(dismiss, SEARCH_HIGHLIGHT_MS);
    return cleanup;
  } catch {
    cleanup();
    return null;
  }
}
