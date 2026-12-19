import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  previewNavigateMessage,
  previewErrorMessage,
  previewReadyMessage,
  previewReloadMessage,
} from "../lib/preview-session";
import { previewWidthMessage } from "../lib/preview-width";
import { MarkdownViewer } from "./MarkdownViewer";

type PreviewSourceWindow = Window & { previewSource?: { path: string; html: string } };

const viewportApi = vi.hoisted(() => ({
  observeMermaidFences: vi.fn(() => () => {}),
}));

vi.mock("./mermaid-viewport", () => ({
  observeMermaidFences: viewportApi.observeMermaidFences,
}));

const mermaidHold = vi.hoisted(() => ({
  hold: false,
  finish: new Map<number, () => void>(),
}));

vi.mock("./MermaidBlock", () => ({
  replaceMermaidBlocksIn: vi.fn((_container: HTMLElement, gen: number) => {
    if (!mermaidHold.hold) return Promise.resolve();
    return new Promise<void>((resolve) => {
      mermaidHold.finish.set(gen, resolve);
    });
  }),
  renderMermaidFence: vi.fn(async () => {}),
}));

beforeEach(() => {
  viewportApi.observeMermaidFences.mockClear();
  mermaidHold.hold = false;
  mermaidHold.finish.clear();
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
  delete (window as PreviewSourceWindow).previewSource;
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

    let clock = 0;
    vi.spyOn(performance, "now").mockImplementation(() => {
      clock += 8;
      return clock;
    });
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
    expect((window as PreviewSourceWindow).previewSource).toEqual({
      path: "docs/a.md",
      html,
    });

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

  it("keeps front matter out of the outline", async () => {
    const html = [
      '<div class="frontmatter"><dl class="frontmatter-fields">',
      '<div class="frontmatter-field"><dt class="frontmatter-key">title</dt><dd class="frontmatter-value">我的笔记</dd></div>',
      '<div class="frontmatter-field"><dt class="frontmatter-key">tags</dt><dd class="frontmatter-value"><span class="frontmatter-tag">sre</span></dd></div>',
      "</dl></div>",
      "<h1>Body Title</h1>",
    ].join("");
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(html, { status: 200, headers: { "Content-Type": "text/html" } }),
      ),
    );
    const view = render(<MarkdownViewer initialPath="docs/frontmatter.md" />);
    await waitFor(() => {
      const content = view.container.querySelector("#content");
      expect(content?.querySelector(".frontmatter")?.textContent).toContain("我的笔记");
      expect(content?.querySelector(".frontmatter-tag")?.textContent).toBe("sre");
      expect(
        content?.querySelector(".frontmatter")?.querySelectorAll("h1, h2, h3").length,
      ).toBe(0);
      const links = Array.from(view.container.querySelectorAll("#toc-nav a.toc-link"));
      expect(links.map((a) => a.textContent?.trim())).toEqual(["Body Title"]);
    });
  });

  it("does not enhance front matter content", async () => {
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
      frames.push(cb);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", vi.fn());
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    const html = [
      '<div class="frontmatter"><dl class="frontmatter-fields">',
      '<div class="frontmatter-field"><dt class="frontmatter-key">title</dt><dd class="frontmatter-value">$x$</dd></div>',
      '<div class="frontmatter-field"><dt class="frontmatter-key">diagram</dt><dd class="frontmatter-value"><pre class="frontmatter-nested">graph TD\nA--&gt;B</pre></dd></div>',
      "</dl></div>",
      '<p>Body math <span class="math-inline">y</span></p>',
      '<pre><code class="language-js">const n = 1;</code></pre>',
      '<pre><code class="language-mermaid">graph TD\nB--&gt;C</code></pre>',
    ].join("");
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(html, { status: 200, headers: { "Content-Type": "text/html" } }),
      ),
    );
    const view = render(<MarkdownViewer initialPath="docs/frontmatter.md" />);
    await waitFor(() => {
      expect(postMessage).toHaveBeenCalledWith(
        previewReadyMessage("docs/frontmatter.md"),
        window.location.origin,
      );
    });

    const content = view.container.querySelector("#content") as HTMLElement;
    const card = content.querySelector(".frontmatter") as HTMLElement;
    expect(card.textContent).toContain("$x$");
    expect(card.textContent).toContain("graph TD");

    const first = frames.splice(0, frames.length);
    for (const cb of first) cb(0);
    await waitFor(() => expect(viewportApi.observeMermaidFences).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(frames.length).toBeGreaterThan(0));
    const second = frames.splice(0, frames.length);
    for (const cb of second) cb(0);

    await waitFor(() => {
      expect(content.querySelector(".katex")).toBeTruthy();
      expect(content.querySelector("code.hljs")).toBeTruthy();
    });
    expect(card.querySelector(".katex")).toBeNull();
    expect(card.querySelector("code.hljs")).toBeNull();
    expect(card.querySelectorAll('[class*="mermaid"]').length).toBe(0);
    expect(content.querySelector("code.language-mermaid")).toBeTruthy();
    expect(card.textContent).toContain("$x$");
    expect(card.textContent).toContain("graph TD");
  });

  it("keeps the previous body until reload enhancement finishes", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    vi.stubGlobal("scrollTo", vi.fn());
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        calls += 1;
        const body = calls === 1 ? "<h1>Old Title</h1><p>OLD BODY</p>" : "<h1>New Title</h1><p>NEW BODY</p><pre><code class=\"language-mermaid\">g</code></pre>";
        return new Response(body, { status: 200, headers: { "Content-Type": "text/html" } });
      }),
    );
    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("OLD BODY");
      expect(view.container.querySelector("#toc-nav")?.textContent).toContain("Old Title");
    });
    const scrolls = (window.scrollTo as ReturnType<typeof vi.fn>).mock.calls.length;
    mermaidHold.hold = true;
    dispatchParentMessage(previewReloadMessage("docs/a.md"));
    await waitFor(() => expect(mermaidHold.finish.size).toBe(1));
    const staging = document.querySelector("[data-md-staging]") as HTMLElement | null;
    expect(staging?.classList.contains("markdown-body")).toBe(true);
    expect(staging?.style.boxSizing).toBe("content-box");
    expect(staging?.style.height).toBe("0px");
    expect(staging?.style.overflow).toBe("hidden");
    expect(staging?.style.padding).toBe("0px");
    const visibleId = view.container.querySelector("#content h1")?.id ?? "";
    expect(visibleId).not.toBe("");
    expect(document.querySelectorAll(`[id="${visibleId}"]`).length).toBe(1);
    expect(staging?.querySelector("h1")?.id ?? "").toBe("");
    expect(view.container.querySelector("#content")?.textContent).toContain("OLD BODY");
    expect(view.container.querySelector("#content")?.textContent).not.toContain("NEW BODY");
    expect(view.container.querySelector("#toc-nav")?.textContent).toContain("Old Title");
    expect(view.container.querySelector("#toc-nav")?.textContent).not.toContain("New Title");
    const readyCount = () =>
      postMessage.mock.calls.filter((c) => (c[0] as { type?: string }).type === "preview-ready").length;
    const readyBefore = readyCount();
    const finish = mermaidHold.finish.values().next().value as () => void;
    finish();
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("NEW BODY");
      expect(view.container.querySelector("#toc-nav")?.textContent).toContain("New Title");
    });
    expect(readyCount()).toBe(readyBefore + 1);
    const source = (window as PreviewSourceWindow).previewSource;
    expect(source?.path).toBe("docs/a.md");
    expect(source?.html).toContain("NEW BODY");
    expect(source?.html).toContain("language-mermaid");
    expect((window.scrollTo as ReturnType<typeof vi.fn>).mock.calls.length).toBe(scrolls);
  });

  it("posts preview-error and keeps the body when reload fetch fails", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        calls += 1;
        if (calls === 1) {
          return new Response("<p>KEEP</p>", { status: 200, headers: { "Content-Type": "text/html" } });
        }
        return new Response("", { status: 500 });
      }),
    );
    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("KEEP");
    });
    dispatchParentMessage(previewReloadMessage("docs/a.md"));
    await waitFor(() => {
      expect(postMessage).toHaveBeenCalledWith(
        previewErrorMessage("docs/a.md"),
        window.location.origin,
      );
    });
    expect(view.container.querySelector("#content")?.textContent).toContain("KEEP");
  });

  it("keeps enhancement running when reload fetch fails", async () => {
    const disconnect = vi.fn();
    viewportApi.observeMermaidFences.mockReturnValue(disconnect);
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        calls += 1;
        if (calls === 1) {
          return new Response("<p>STILL ENHANCING</p>", {
            status: 200,
            headers: { "Content-Type": "text/html" },
          });
        }
        return new Response("", { status: 500 });
      }),
    );

    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("STILL ENHANCING");
      expect(viewportApi.observeMermaidFences).toHaveBeenCalledTimes(1);
    });

    dispatchParentMessage(previewReloadMessage("docs/a.md"));

    await waitFor(() => {
      expect(postMessage).toHaveBeenCalledWith(
        previewErrorMessage("docs/a.md"),
        window.location.origin,
      );
    });
    expect(view.container.querySelector("#content")?.textContent).toContain("STILL ENHANCING");
    expect(disconnect).not.toHaveBeenCalled();
  });

  it("drops a reload staging tree when a newer click wins", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        calls += 1;
        const url = String(input);
        if (url.includes("b.md")) {
          return new Response("<p>CLICK B</p>", { status: 200, headers: { "Content-Type": "text/html" } });
        }
        const body = calls === 1 ? "<p>OLD</p>" : "<p>RELOAD</p>";
        return new Response(body, { status: 200, headers: { "Content-Type": "text/html" } });
      }),
    );
    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("OLD");
    });
    mermaidHold.hold = true;
    dispatchParentMessage(previewReloadMessage("docs/a.md"));
    await waitFor(() => expect(mermaidHold.finish.size).toBe(1));
    dispatchParentMessage(previewNavigateMessage("docs/b.md"));
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("CLICK B");
    });
    const finish = mermaidHold.finish.values().next().value as () => void;
    finish();
    await new Promise((r) => setTimeout(r, 20));
    expect(view.container.querySelector("#content")?.textContent).toContain("CLICK B");
    expect(view.container.querySelector("#content")?.textContent).not.toContain("RELOAD");
  });

  it("drops a reload that finishes after a newer click paints", async () => {
    const postMessage = vi.fn();
    vi.stubGlobal("parent", { postMessage });
    let resolveB: (value: Response) => void = () => {};
    const slowB = new Promise<Response>((resolve) => {
      resolveB = resolve;
    });
    let aCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("b.md")) return slowB;
        aCalls += 1;
        const body = aCalls === 1 ? "<p>A ONE</p>" : "<p>A TWO</p>";
        return new Response(body, { status: 200, headers: { "Content-Type": "text/html" } });
      }),
    );
    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("A ONE");
    });
    mermaidHold.hold = true;
    dispatchParentMessage(previewNavigateMessage("docs/b.md"));
    dispatchParentMessage(previewReloadMessage("docs/a.md"));
    await waitFor(() => expect(mermaidHold.finish.size).toBe(1));
    resolveB(new Response("<p>B BODY</p>", { status: 200, headers: { "Content-Type": "text/html" } }));
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("B BODY");
    });
    const finish = mermaidHold.finish.values().next().value as () => void;
    finish();
    await new Promise((r) => setTimeout(r, 20));
    expect(view.container.querySelector("#content")?.textContent).toContain("B BODY");
    expect(view.container.querySelector("#content")?.textContent).not.toContain("A TWO");
    expect(view.container.querySelector("#content")?.getAttribute("data-path")).toBe("docs/b.md");
  });

  it("does not let a stale prose queue change the newer body", async () => {
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
      frames.push(cb);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", vi.fn());
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        const html = url.includes("b.md")
          ? "<p>NEW BODY</p>"
          : '<pre><code class="language-js">OLD CODE</code></pre>';
        return new Response(html, { status: 200, headers: { "Content-Type": "text/html" } });
      }),
    );
    const view = render(<MarkdownViewer initialPath="docs/a.md" />);
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("OLD CODE");
    });
    const queued = frames.splice(0, frames.length);
    for (const cb of queued) cb(0);
    dispatchParentMessage(previewNavigateMessage("docs/b.md"));
    await waitFor(() => {
      expect(view.container.querySelector("#content")?.textContent).toContain("NEW BODY");
    });
    for (let i = 0; i < 5; i++) {
      const batch = frames.splice(0, frames.length);
      for (const cb of batch) cb(0);
      await Promise.resolve();
    }
    expect(view.container.querySelector("#content")?.textContent).toContain("NEW BODY");
    expect(view.container.querySelector("#content")?.textContent).not.toContain("OLD CODE");
  });

  it("boots at wide and does not read localStorage", () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("skip load")));
    const getItem = vi.fn(() => "full");
    vi.stubGlobal("localStorage", { getItem, setItem: vi.fn(), removeItem: vi.fn() });
    render(<MarkdownViewer initialPath="docs/a.md" />);
    expect(document.documentElement.getAttribute("data-md-width")).toBe("wide");
    expect(getItem).not.toHaveBeenCalled();
  });
});
