import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  previewNavigateMessage,
  previewReadyMessage,
} from "../lib/preview-session";
import { previewWidthMessage } from "../lib/preview-width";
import { MarkdownViewer } from "./MarkdownViewer";

const viewportApi = vi.hoisted(() => ({
  observeMermaidFences: vi.fn(() => () => {}),
}));

vi.mock("./mermaid-viewport", () => ({
  observeMermaidFences: (...args: unknown[]) => viewportApi.observeMermaidFences(...args),
}));

vi.mock("./MermaidBlock", () => ({
  replaceMermaidBlocksIn: vi.fn(async () => {}),
  renderMermaidFence: vi.fn(async () => {}),
}));

beforeEach(() => {
  viewportApi.observeMermaidFences.mockClear();
  vi.stubGlobal("scrollTo", vi.fn());
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
  }));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function dispatchParentMessage(data: unknown) {
  window.dispatchEvent(
    new MessageEvent("message", {
      data,
      origin: window.location.origin,
    }),
  );
}

describe("MarkdownViewer", () => {
  it("applies md-preview-width on documentElement", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("skip load")));
    render(<MarkdownViewer initialPath="docs/a.md" />);
    dispatchParentMessage(previewWidthMessage("full"));
    expect(document.documentElement.getAttribute("data-md-width")).toBe("full");
  });

  it("drops stale navigate when a newer path wins", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });

    let resolveSlow: (value: Response) => void;
    const slow = new Promise<Response>((resolve) => {
      resolveSlow = resolve;
    });

    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("slow.md")) {
        return slow;
      }
      if (url.includes("fast.md")) {
        return Promise.resolve(
          new Response("# Fast", { status: 200, headers: { "Content-Type": "text/plain" } }),
        );
      }
      return Promise.resolve(new Response("", { status: 404 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<MarkdownViewer initialPath="docs/slow.md" />);

    dispatchParentMessage(previewNavigateMessage("docs/fast.md"));

    resolveSlow!(
      new Response("# Slow", { status: 200, headers: { "Content-Type": "text/plain" } }),
    );

    await waitFor(() => {
      expect(postMessage).toHaveBeenCalledWith(
        previewReadyMessage("docs/fast.md"),
        window.location.origin,
      );
    });

    const readyPaths = postMessage.mock.calls
      .filter((c) => (c[0] as { type?: string }).type === "preview-ready")
      .map((c) => (c[0] as { path: string }).path);
    expect(readyPaths).not.toContain("docs/slow.md");
  });

  it("posts preview-ready before highlight or the mermaid observer", async () => {
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
      frames.push(cb);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", vi.fn());
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    const html = [
      "<h1>Title</h1>",
      '<pre><code class="language-js">one</code></pre>',
      '<pre><code class="language-js">two</code></pre>',
      '<a href="https://example.com/docs">Docs</a>',
    ].join("");
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(html, { status: 200, headers: { "Content-Type": "text/html" } }),
      ),
    );

    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(postMessage).toHaveBeenCalledWith(
        previewReadyMessage("docs/a.md"),
        window.location.origin,
      );
    });

    const content = view.container.querySelector("#content");
    expect(content?.querySelector("h1")?.textContent).toBe("Title");
    expect(content?.querySelector("h1")?.id).toBeTruthy();
    expect(content?.querySelectorAll("code.hljs").length).toBe(0);
    expect(viewportApi.observeMermaidFences).not.toHaveBeenCalled();
    const link = content?.querySelector("a");
    expect(link?.getAttribute("target")).toBe("_blank");
    expect(link?.getAttribute("rel")).toBe("noopener noreferrer");
    expect(window.scrollTo).toHaveBeenCalledWith(0, 0);

    const first = frames.splice(0, frames.length);
    for (const cb of first) cb(0);
    await waitFor(() => expect(viewportApi.observeMermaidFences).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(frames.length).toBeGreaterThan(0));

    const second = frames.splice(0, frames.length);
    for (const cb of second) cb(0);
    await waitFor(() => {
      expect(content?.querySelectorAll("code.hljs").length).toBe(1);
    });
  });

  it("posts preview-ready for an empty body and does not start enhancement", async () => {
    const raf = vi.fn();
    vi.stubGlobal("requestAnimationFrame", raf);
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response("  ", { status: 200 })),
    );
    render(<MarkdownViewer initialPath="docs/empty.md" />);
    await waitFor(() => {
      expect(postMessage).toHaveBeenCalledWith(
        previewReadyMessage("docs/empty.md"),
        window.location.origin,
      );
    });
    expect(raf).not.toHaveBeenCalled();
    expect(viewportApi.observeMermaidFences).not.toHaveBeenCalled();
    const { replaceMermaidBlocksIn } = await import("./MermaidBlock");
    expect(replaceMermaidBlocksIn).not.toHaveBeenCalled();
  });

  it("fetches pre-rendered HTML from /api/html and renders it into #content", async () => {
    const html = [
      "<table><thead><tr><th>Feature</th><th>Status</th></tr></thead>",
      "<tbody><tr><td>Preview</td><td>ok</td></tr></tbody></table>",
      '<ul><li><input type="checkbox" checked disabled> done</li>',
      '<li><input type="checkbox" disabled> todo</li></ul>',
      '<pre><code class="language-js">const greeting = "hello";</code></pre>',
    ].join("");
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(html, { status: 200, headers: { "Content-Type": "text/html" } }),
    );
    vi.stubGlobal("fetch", fetchMock);
    const view = render(<MarkdownViewer initialPath="docs/gfm.md" />);
    await waitFor(() => {
      const content = view.container.querySelector("#content");
      expect(content?.querySelector("table")).toBeTruthy();
      expect(content?.textContent).toContain("Feature");
      expect(content?.textContent).toContain("Preview");
      expect(content?.textContent).toContain("ok");
      const boxes = content?.querySelectorAll('input[type="checkbox"]') ?? [];
      expect(boxes.length).toBe(2);
      expect((boxes[0] as HTMLInputElement).checked).toBe(true);
      expect((boxes[1] as HTMLInputElement).checked).toBe(false);
      const code = content?.querySelector("pre code.language-js");
      expect(code?.textContent).toContain("greeting");
    });
    expect(String(fetchMock.mock.calls[0][0])).toBe("/api/html/docs/gfm.md");
  });

  it("shows an error when /api/html fails", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response("", { status: 500 })),
    );
    const view = render(<MarkdownViewer initialPath="docs/bad.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#error")?.textContent).toBe(
        "Failed to load markdown.",
      );
    });
    expect(postMessage).toHaveBeenCalledWith(
      previewReadyMessage("docs/bad.md"),
      window.location.origin,
    );
    expect(viewportApi.observeMermaidFences).not.toHaveBeenCalled();
  });

  it("assigns heading ids and wires TOC nav links after paint", async () => {
    const html = "<h1>Alpha</h1><h2>Beta</h2><h3>Gamma</h3>";
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(html, {
          status: 200,
          headers: { "Content-Type": "text/html" },
        }),
      ),
    );
    const view = render(<MarkdownViewer initialPath="docs/toc.md" />);
    await waitFor(() => {
      const content = view.container.querySelector("#content");
      const headings = Array.from(content?.querySelectorAll("h1, h2, h3") ?? []);
      expect(headings.length).toBe(3);
      const ids = headings.map((h) => h.getAttribute("id"));
      expect(ids.every(Boolean)).toBe(true);

      const nav = view.container.querySelector("#toc-nav");
      expect(nav).toBeTruthy();
      const links = Array.from(nav?.querySelectorAll("a.toc-link") ?? []);
      expect(links.length).toBe(3);
      expect(links.map((a) => a.getAttribute("href"))).toEqual(
        ids.map((id) => "#" + id),
      );
      expect(links.map((a) => a.textContent?.trim())).toEqual([
        "Alpha",
        "Beta",
        "Gamma",
      ]);
      expect(links.filter((a) => a.className.includes("active")).length).toBe(1);
    });
  });
});
