import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MarkdownViewer } from "./MarkdownViewer";

const fenceApi = vi.hoisted(() => ({
  renderMermaidFence: vi.fn(async (_code: HTMLElement) => {}),
  replaceMermaidBlocksIn: vi.fn(async () => {}),
}));

vi.mock("./MermaidBlock", () => fenceApi);

class ImmediateIO {
  constructor(private readonly callback: IntersectionObserverCallback) {}
  observe(target: Element) {
    this.callback(
      [{ target, isIntersecting: true, intersectionRatio: 1 } as IntersectionObserverEntry],
      this as unknown as IntersectionObserver,
    );
  }
  unobserve() {}
  disconnect() {}
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
}

describe("MarkdownViewer mermaid viewport", () => {
  afterEach(() => {
    cleanup();
    fenceApi.renderMermaidFence.mockClear();
    vi.unstubAllGlobals();
  });

  it("renders an intersecting fence through the real observer", async () => {
    vi.stubGlobal("scrollTo", vi.fn());
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
      frames.push(cb);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", vi.fn());
    vi.stubGlobal("IntersectionObserver", ImmediateIO);
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response('<pre><code class="language-mermaid">graph TD</code></pre>', {
          status: 200,
          headers: { "Content-Type": "text/html" },
        }),
      ),
    );

    render(<MarkdownViewer initialPath="docs/diagram.md" />);
    await waitFor(() => {
      expect(document.querySelector("#content code.language-mermaid")?.textContent).toBe("graph TD");
    });
    expect(fenceApi.renderMermaidFence).not.toHaveBeenCalled();

    for (const cb of frames.splice(0, frames.length)) cb(0);
    await waitFor(() => {
      expect(fenceApi.renderMermaidFence).toHaveBeenCalledTimes(1);
    });
    const code = fenceApi.renderMermaidFence.mock.calls[0][0] as HTMLElement;
    expect(code.textContent).toBe("graph TD");
  });
});
