import { afterEach, describe, expect, it, vi } from "vitest";
import { observeMermaidFences, type MermaidRenderer } from "./mermaid-viewport";

type FakeEntry = { target: Element; isIntersecting: boolean };

class FakeIO {
  static last: FakeIO | null = null;
  observed: Element[] = [];
  disconnected = false;
  readonly init: IntersectionObserverInit | undefined;
  constructor(
    private readonly callback: IntersectionObserverCallback,
    init?: IntersectionObserverInit,
  ) {
    this.init = init;
    FakeIO.last = this;
  }
  observe(el: Element) {
    this.observed.push(el);
  }
  unobserve(el: Element) {
    this.observed = this.observed.filter((item) => item !== el);
  }
  disconnect() {
    this.disconnected = true;
  }
  takeRecords(): IntersectionObserverEntry[] {
    return [];
  }
  emit(targets: Element[], isIntersecting: boolean) {
    const entries = targets.map((target) => ({ target, isIntersecting }) as FakeEntry);
    this.callback(entries as unknown as IntersectionObserverEntry[], this as unknown as IntersectionObserver);
  }
}

function twoFences(): { container: HTMLElement; first: HTMLElement; second: HTMLElement } {
  const container = document.createElement("div");
  container.innerHTML = [
    '<pre><code class="language-mermaid">A</code></pre>',
    '<pre><code class="language-mermaid">B</code></pre>',
  ].join("");
  const codes = Array.from(container.querySelectorAll("code")) as HTMLElement[];
  document.body.appendChild(container);
  return { container, first: codes[0], second: codes[1] };
}

describe("observeMermaidFences", () => {
  afterEach(() => {
    document.body.replaceChildren();
    vi.unstubAllGlobals();
    FakeIO.last = null;
  });

  it("does not load a renderer when there are no fences", () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    const loadRenderer = vi.fn();
    const container = document.createElement("div");
    container.innerHTML = "<p>Hello</p>";
    const stop = observeMermaidFences({
      container,
      gen: 1,
      currentGen: () => 1,
      loadRenderer,
    });
    expect(loadRenderer).not.toHaveBeenCalled();
    expect(FakeIO.last).toBeNull();
    stop();
  });

  it("observes with a 400px viewport margin and renders in document order, one at a time", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    let releaseFirst: (() => void) | null = null;
    const renderFence = vi.fn((_code: HTMLElement) =>
      new Promise<void>((resolve) => {
        releaseFirst = resolve;
      }),
    );
    const loadRenderer = vi.fn(async (): Promise<MermaidRenderer> => ({ renderFence }));
    const { container, first, second } = twoFences();

    observeMermaidFences({
      container,
      gen: 1,
      currentGen: () => 1,
      loadRenderer,
    });

    expect(FakeIO.last?.init).toEqual({ root: null, rootMargin: "400px", threshold: 0 });
    expect(loadRenderer).not.toHaveBeenCalled();

    FakeIO.last!.emit([second, first], true);
    await vi.waitFor(() => expect(renderFence).toHaveBeenCalledTimes(1));
    expect(renderFence.mock.calls[0][0]).toBe(first);
    expect(loadRenderer).toHaveBeenCalledTimes(1);

    releaseFirst!();
    await vi.waitFor(() => expect(renderFence).toHaveBeenCalledTimes(2));
    expect(renderFence.mock.calls[1][0]).toBe(second);
  });

  it("drops a queued fence after disconnect", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    let releaseFirst: (() => void) | null = null;
    const renderFence = vi.fn((_code: HTMLElement) =>
      new Promise<void>((resolve) => {
        releaseFirst = resolve;
      }),
    );
    const { container, first, second } = twoFences();
    const stop = observeMermaidFences({
      container,
      gen: 1,
      currentGen: () => 1,
      loadRenderer: async () => ({ renderFence }),
    });

    FakeIO.last!.emit([first, second], true);
    await vi.waitFor(() => expect(renderFence).toHaveBeenCalledTimes(1));
    stop();
    expect(FakeIO.last?.disconnected).toBe(true);
    releaseFirst!();
    await Promise.resolve();
    expect(renderFence).toHaveBeenCalledTimes(1);
    expect(renderFence.mock.calls[0][0]).toBe(first);
  });

  it("stops when the renderer fails to load", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    const loadRenderer = vi.fn(async (): Promise<MermaidRenderer> => {
      throw new Error("load failed");
    });
    const { first } = twoFences();
    observeMermaidFences({
      container: first.parentElement!.parentElement!,
      gen: 1,
      currentGen: () => 1,
      loadRenderer,
    });

    FakeIO.last!.emit([first], true);
    await vi.waitFor(() => expect(loadRenderer).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(loadRenderer).toHaveBeenCalledTimes(1);
  });

  it("stops when the renderer throws before returning a promise", async () => {
    vi.stubGlobal("IntersectionObserver", FakeIO);
    const loadRenderer = vi.fn((): Promise<MermaidRenderer> => {
      throw new Error("sync");
    });
    const { first } = twoFences();
    observeMermaidFences({
      container: first.parentElement!.parentElement!,
      gen: 1,
      currentGen: () => 1,
      loadRenderer,
    });

    FakeIO.last!.emit([first], true);
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(loadRenderer).toHaveBeenCalledTimes(1);
  });
});
