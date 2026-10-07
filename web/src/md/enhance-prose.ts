import hljs from "highlight.js";
import katex from "katex";
import "highlight.js/styles/github-dark.min.css";
import "katex/dist/katex.min.css";

export type ProseQueues = {
  code: HTMLElement[];
  math: HTMLElement[];
};

const FRAME_BUDGET_MS = 8;

function isProseCode(el: Element): el is HTMLElement {
  if (!(el instanceof HTMLElement)) return false;
  if (el.classList.contains("language-mermaid")) return false;
  return el.closest("pre.mermaid-source") == null;
}

export function listCodeBlocks(root: ParentNode): HTMLElement[] {
  return Array.from(root.querySelectorAll("pre code")).filter(isProseCode);
}

export function listMathElements(root: ParentNode): HTMLElement[] {
  return Array.from(root.querySelectorAll(".math-inline, .math-display")) as HTMLElement[];
}

export function takeProseQueues(root: ParentNode): ProseQueues {
  return { code: listCodeBlocks(root), math: listMathElements(root) };
}

export function highlightCodeBlock(block: HTMLElement): void {
  if (!isProseCode(block)) return;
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

export function drainProseFrame(queues: ProseQueues, budgetMs = FRAME_BUDGET_MS): boolean {
  const start = performance.now();
  const more = () => queues.code.length > 0 || queues.math.length > 0;
  while (more()) {
    const code = queues.code.shift();
    if (code?.isConnected) highlightCodeBlock(code);
    const math = queues.math.shift();
    if (math?.isConnected) renderMathElement(math);
    if (performance.now() - start >= budgetMs) break;
  }
  return more();
}
