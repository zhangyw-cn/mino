import { describe, expect, it, vi } from "vitest";

const mermaidApi = vi.hoisted(() => ({
  initialize: vi.fn(),
  run: vi.fn(async () => {}),
}));

vi.mock("mermaid", () => ({ default: mermaidApi }));

import * as mermaidBlock from "../lib/mermaid-block";
import { renderMermaidFence, replaceMermaidBlocksIn } from "./MermaidBlock";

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

  it("does not close fullscreen while enhancing a staging tree", async () => {
    const close = vi.spyOn(mermaidBlock, "closeMermaidFullscreen");
    const container = document.createElement("div");
    container.innerHTML = '<pre><code class="language-mermaid">graph TD</code></pre>';
    document.body.appendChild(container);
    await replaceMermaidBlocksIn(container, 1, () => 1);
    expect(close).not.toHaveBeenCalled();
    container.remove();
  });
});
