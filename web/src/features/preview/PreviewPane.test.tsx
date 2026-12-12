import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { previewErrorMessage, previewReadyMessage } from "../../lib/preview-session";
import type { SearchLocateRequest } from "../../lib/search-locate";
import * as searchLocate from "../../lib/search-locate";
import { previewURL } from "./preview-url";
import { PreviewPane, type PreviewOpenSignal } from "./PreviewPane";

function frameDocument(html: string): Document {
  const doc = new DOMParser().parseFromString(html, "text/html");
  const proto = Object.getPrototypeOf(doc.createRange()) as Range;
  if (typeof proto.getBoundingClientRect !== "function") {
    proto.getBoundingClientRect = () =>
      ({
        x: 0,
        y: 0,
        top: 0,
        left: 0,
        right: 0,
        bottom: 0,
        width: 0,
        height: 0,
        toJSON() {
          return {};
        },
      }) as DOMRect;
  }
  return doc;
}

const deletedHighlights: string[] = [];

function installPreview(node: HTMLIFrameElement, path: string, html: string) {
  const doc = frameDocument(html);
  const highlights = {
    map: new Map<string, unknown>(),
    set(name: string, value: unknown) { this.map.set(name, value); },
    delete(name: string) {
      deletedHighlights.push(name);
      this.map.delete(name);
    },
  };
  const win = {
    document: doc,
    HTMLElement: window.HTMLElement,
    HTMLDetailsElement: window.HTMLDetailsElement,
    getComputedStyle: window.getComputedStyle.bind(window),
    scrollBy() {},
    setTimeout: window.setTimeout.bind(window),
    clearTimeout: window.clearTimeout.bind(window),
    location: { origin: window.location.origin, pathname: `/apps/${path}` },
    Highlight: class { constructor(...ranges: Range[]) { this.ranges = ranges; } ranges: Range[] },
    CSS: { highlights },
    postMessage: vi.fn(),
  };
  Object.defineProperty(node, "contentDocument", { configurable: true, get: () => doc });
  Object.defineProperty(node, "contentWindow", { configurable: true, get: () => win });
  return win;
}

function highlightsOf(win: ReturnType<typeof installPreview>) {
  return win.CSS.highlights.map;
}

const helloLoc: SearchLocateRequest = {
  path: "hello.html",
  nonce: 1,
  loc: { line: 0, text: "hello", ranges: [[0, 5]] },
};

afterEach(() => cleanup());

describe("previewURL", () => {
  it("encodes path segments", () => {
    vi.stubGlobal("Date", { now: () => 1 });
    expect(previewURL("docs/sample.md")).toBe("/apps/docs/sample.md?t=1");
    vi.unstubAllGlobals();
  });
});

describe("PreviewPane", () => {
  it("shows empty state when path is empty", () => {
    const signal: PreviewOpenSignal = { path: "", force: false, nonce: 1 };
    const view = render(
      <PreviewPane openSignal={signal} previewWidth="wide" />,
    );
    const title = view.getByText("No preview selected");
    expect(title.className).toContain("text-fg");
    expect(view.getByText("Choose an HTML or Markdown file from the sidebar.").className).toContain(
      "text-body",
    );
  });

  it("binds Quick Open and search hotkeys on same-origin iframe load", async () => {
    const onQuickOpenHotkey = vi.fn();
    const onSearchHotkey = vi.fn();
    const listeners = new Map<string, EventListener>();
    const fakeDoc = {
      addEventListener(type: string, listener: EventListener) {
        listeners.set(type, listener);
      },
      removeEventListener(type: string) {
        listeners.delete(type);
      },
    };
    const fakeIframe = {
      contentDocument: fakeDoc,
      contentWindow: {
        postMessage: vi.fn(),
        location: { origin: window.location.origin, pathname: "/apps/hello.html" },
      },
    } as unknown as HTMLIFrameElement;

    const signal: PreviewOpenSignal = {
      path: "hello.html",
      force: false,
      nonce: 2,
    };
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        onQuickOpenHotkey={onQuickOpenHotkey}
        onSearchHotkey={onSearchHotkey}
        onIframeRef={(node) => {
          if (node) {
            Object.defineProperty(node, "contentDocument", {
              configurable: true,
              get: () => fakeDoc,
            });
            Object.defineProperty(node, "contentWindow", {
              configurable: true,
              get: () => fakeIframe.contentWindow,
            });
          }
        }}
      />,
    );

    const iframe = view.container.querySelector("iframe");
    expect(iframe).toBeTruthy();
    iframe?.dispatchEvent(new Event("load"));

    const keydown = listeners.get("keydown");
    expect(keydown).toBeTypeOf("function");
    const event = new KeyboardEvent("keydown", {
      key: "p",
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    });
    keydown?.(event);
    expect(onQuickOpenHotkey).toHaveBeenCalledTimes(1);
    expect(onSearchHotkey).not.toHaveBeenCalled();

    const searchEvent = new KeyboardEvent("keydown", {
      key: "F",
      ctrlKey: true,
      shiftKey: true,
      bubbles: true,
      cancelable: true,
    });
    keydown?.(searchEvent);
    expect(onSearchHotkey).toHaveBeenCalledTimes(1);
    expect(onQuickOpenHotkey).toHaveBeenCalledTimes(1);
  });

  it("locates an html file after load and does not change src for a later snippet", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    let win: ReturnType<typeof installPreview> | null = null;
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={helloLoc}
        onIframeRef={(node) => {
          if (node && !win) win = installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    const iframe = view.container.querySelector("iframe");
    expect(highlightsOf(win!).size).toBe(0);
    const src = iframe?.getAttribute("src");
    act(() => {
      iframe?.dispatchEvent(new Event("load"));
    });
    expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
    deletedHighlights.length = 0;
    view.rerender(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={{ ...helloLoc, nonce: 2, loc: { line: 0, text: "hello", ranges: [[0, 2]] } }}
        onIframeRef={(node) => {
          if (node && !win) win = installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    expect(iframe?.getAttribute("src")).toBe(src);
    expect(deletedHighlights).toContain("mino-search-line");
    expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
  });

  it("waits for preview-ready before locating markdown", () => {
    const signal: PreviewOpenSignal = { path: "docs/a.md", force: false, nonce: 1 };
    let win: ReturnType<typeof installPreview> | null = null;
    const locate: SearchLocateRequest = {
      path: "docs/a.md",
      nonce: 1,
      loc: { line: 0, text: "正文", ranges: [] },
    };
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={locate}
        onIframeRef={(node) => {
          if (node) {
            win = installPreview(node, "docs/a.md", '<main id="content"><p>正文</p></main>');
          }
        }}
      />,
    );
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(highlightsOf(win!).size).toBe(0);
    act(() => {
      window.dispatchEvent(new MessageEvent("message", {
        origin: window.location.origin,
        data: previewReadyMessage("docs/a.md"),
      }));
    });
    expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
  });

  it("does not highlight when the preview text differs", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    let win: ReturnType<typeof installPreview> | null = null;
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={{ ...helloLoc, loc: { line: 0, text: "nope", ranges: [] } }}
        onIframeRef={(node) => {
          if (node) win = installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(highlightsOf(win!).size).toBe(0);
    expect(view.container.querySelector("iframe")?.className).not.toContain("preview-pending");
  });

  it("keeps the html iframe hidden until the locate scroll is written", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    let iframe: HTMLIFrameElement | null = null;
    const spy = vi.spyOn(searchLocate, "revealSearchLine").mockImplementation(() => {
      expect(iframe?.className).toContain("preview-pending");
      return () => {};
    });
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={helloLoc}
        onIframeRef={(node) => {
          iframe = node;
          if (node) installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    expect(view.container.querySelector("iframe")?.className).toContain("preview-pending");
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(spy).toHaveBeenCalled();
    expect(view.container.querySelector("iframe")?.className).not.toContain("preview-pending");
    spy.mockRestore();
  });

  it("keeps preview-pending until the shown file is the locate target", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={helloLoc}
        onIframeRef={(node) => {
          if (node) installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    expect(view.container.querySelector("iframe")?.className).toContain("preview-pending");
  });

  it("releases the previous locate when the preview shows another file", () => {
    const release = vi.fn();
    vi.spyOn(searchLocate, "revealSearchLine").mockReturnValue(release);
    const frame: { win: ReturnType<typeof installPreview> | null } = { win: null };
    const view = render(
      <PreviewPane
        openSignal={{ path: "hello.html", force: false, nonce: 2 }}
        previewWidth="wide"
        locate={helloLoc}
        onIframeRef={(node) => {
          if (node) frame.win = installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(release).not.toHaveBeenCalled();
    view.rerender(
      <PreviewPane
        openSignal={{ path: "other.html", force: false, nonce: 3 }}
        previewWidth="wide"
        locate={helloLoc}
      />,
    );
    expect(view.container.querySelector("iframe")?.className).toContain("preview-pending");
    if (frame.win) frame.win.location.pathname = "/apps/other.html";
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(release).toHaveBeenCalledTimes(1);
    vi.restoreAllMocks();
  });

  it("drops preview-pending on html load when there is no locate", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        onIframeRef={(node) => {
          if (node) installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    expect(view.container.querySelector("iframe")?.className).toContain("preview-pending");
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(view.container.querySelector("iframe")?.className).not.toContain("preview-pending");
  });

  it("drops preview-pending when the html document cannot be read", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={helloLoc}
        onIframeRef={(node) => {
          if (!node) return;
          installPreview(node, "hello.html", "<p>hello</p>");
          Object.defineProperty(node, "contentDocument", {
            configurable: true,
            get() {
              throw new Error("cross-origin");
            },
          });
        }}
      />,
    );
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    expect(view.container.querySelector("iframe")?.className).not.toContain("preview-pending");
  });

  it("does not add preview-pending again for another snippet in the same html file", () => {
    const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
    const view = render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={helloLoc}
        onIframeRef={(node) => {
          if (node) installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    act(() => {
      view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
    });
    view.rerender(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={{ ...helloLoc, nonce: 2, loc: { line: 0, text: "hello", ranges: [[0, 2]] } }}
        onIframeRef={(node) => {
          if (node) installPreview(node, "hello.html", "<p>hello</p>");
        }}
      />,
    );
    expect(view.container.querySelector("iframe")?.className).not.toContain("preview-pending");
  });

  it("waits to locate the file again when a switch is still in flight", () => {
    let win: ReturnType<typeof installPreview> | null = null;
    const onIframeRef = (node: HTMLIFrameElement | null) => {
      if (node && !win) {
        win = installPreview(node, "docs/a.md", '<main id="content"><p>正文</p></main>');
      }
    };
    const locateA: SearchLocateRequest = {
      path: "docs/a.md",
      nonce: 1,
      loc: { line: 0, text: "正文", ranges: [] },
    };
    const view = render(
      <PreviewPane
        openSignal={{ path: "docs/a.md", force: false, nonce: 1 }}
        previewWidth="wide"
        locate={locateA}
        onIframeRef={onIframeRef}
      />,
    );
    act(() => {
      window.dispatchEvent(new MessageEvent("message", {
        origin: window.location.origin,
        data: previewReadyMessage("docs/a.md"),
      }));
    });
    expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
    deletedHighlights.length = 0;
    view.rerender(
      <PreviewPane
        openSignal={{ path: "docs/b.md", force: false, nonce: 2 }}
        previewWidth="wide"
        locate={{
          path: "docs/b.md",
          nonce: 2,
          loc: { line: 0, text: "别的", ranges: [] },
        }}
        onIframeRef={onIframeRef}
      />,
    );
    view.rerender(
      <PreviewPane
        openSignal={{ path: "docs/a.md", force: false, nonce: 3 }}
        previewWidth="wide"
        locate={{ ...locateA, nonce: 3 }}
        onIframeRef={onIframeRef}
      />,
    );
    expect(deletedHighlights).not.toContain("mino-search-line");
    act(() => {
      window.dispatchEvent(new MessageEvent("message", {
        origin: window.location.origin,
        data: previewReadyMessage("docs/a.md"),
      }));
    });
    expect(deletedHighlights).toContain("mino-search-line");
    expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
  });

  it("locates again after a same-file reload fails", () => {
    let win: ReturnType<typeof installPreview> | null = null;
    const onIframeRef = (node: HTMLIFrameElement | null) => {
      if (node && !win) {
        win = installPreview(node, "docs/a.md", '<main id="content"><p>正文</p></main>');
      }
    };
    const view = render(
      <PreviewPane
        openSignal={{ path: "docs/a.md", force: false, nonce: 1 }}
        previewWidth="wide"
        locate={{
          path: "docs/a.md",
          nonce: 1,
          loc: { line: 0, text: "正文", ranges: [] },
        }}
        onIframeRef={onIframeRef}
      />,
    );
    act(() => {
      window.dispatchEvent(new MessageEvent("message", {
        origin: window.location.origin,
        data: previewReadyMessage("docs/a.md"),
      }));
    });
    view.rerender(
      <PreviewPane
        openSignal={{ path: "docs/a.md", force: true, nonce: 2 }}
        previewWidth="wide"
        locate={{
          path: "docs/a.md",
          nonce: 1,
          loc: { line: 0, text: "正文", ranges: [] },
        }}
        onIframeRef={onIframeRef}
      />,
    );
    act(() => {
      window.dispatchEvent(new MessageEvent("message", {
        origin: window.location.origin,
        data: previewErrorMessage("docs/a.md"),
      }));
    });
    deletedHighlights.length = 0;
    view.rerender(
      <PreviewPane
        openSignal={{ path: "docs/a.md", force: false, nonce: 3 }}
        previewWidth="wide"
        locate={{
          path: "docs/a.md",
          nonce: 2,
          loc: { line: 0, text: "正文", ranges: [[0, 2]] },
        }}
        onIframeRef={onIframeRef}
      />,
    );
    expect(deletedHighlights).toContain("mino-search-line");
    expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
  });

  it("does not locate after preview-error", () => {
    const signal: PreviewOpenSignal = { path: "docs/a.md", force: false, nonce: 1 };
    let win: ReturnType<typeof installPreview> | null = null;
    render(
      <PreviewPane
        openSignal={signal}
        previewWidth="wide"
        locate={{
          path: "docs/a.md",
          nonce: 1,
          loc: { line: 0, text: "正文", ranges: [] },
        }}
        onIframeRef={(node) => {
          if (node) win = installPreview(node, "docs/a.md", '<main id="content"><p>正文</p></main>');
        }}
      />,
    );
    window.dispatchEvent(new MessageEvent("message", {
      origin: window.location.origin,
      data: previewErrorMessage("docs/a.md"),
    }));
    expect(highlightsOf(win!).size).toBe(0);
  });
});
