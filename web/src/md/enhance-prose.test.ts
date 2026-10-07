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
    '<pre class="mermaid-source"><code>diagram source</code></pre>',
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

  it("stops a frame once the time budget is spent, skipping mermaid", () => {
    let now = 0;
    vi.spyOn(performance, "now").mockImplementation(() => {
      now += 8;
      return now;
    });
    const root = sampleRoot();
    const queues = takeProseQueues(root);

    expect(queues.code.map((el) => el.textContent)).toEqual(["one", "two"]);
    expect(queues.math.map((el) => el.textContent)).toEqual(["a", "b"]);

    expect(drainProseFrame(queues)).toBe(true);
    expect(root.querySelectorAll("code.hljs").length).toBe(1);
    expect(root.querySelectorAll(".katex").length).toBe(1);
    expect(root.querySelector("code.language-mermaid")?.classList.contains("hljs")).toBe(false);
    expect(root.querySelector("pre.mermaid-source code")?.classList.contains("hljs")).toBe(false);

    expect(drainProseFrame(queues)).toBe(false);
    expect(root.querySelectorAll("code.hljs").length).toBe(2);
    expect(root.querySelectorAll(".katex").length).toBe(2);
  });

  it("finishes cheap blocks in one frame while the budget remains", () => {
    vi.spyOn(performance, "now").mockReturnValue(0);
    const root = sampleRoot();
    const queues = takeProseQueues(root);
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
