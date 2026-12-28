import { createRef, Profiler } from "react";
import { act, cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ScrollArea } from "./ScrollArea";

type ScrollElement = HTMLDivElement | HTMLUListElement;

function setMetrics(el: HTMLElement, clientHeight: number, scrollHeight: number, scrollTop = 0) {
  let top = scrollTop;
  Object.defineProperty(el, "clientHeight", { configurable: true, value: clientHeight });
  Object.defineProperty(el, "scrollHeight", { configurable: true, value: scrollHeight });
  Object.defineProperty(el, "scrollTop", {
    configurable: true,
    get: () => top,
    set: (value: number) => {
      top = value;
    },
  });
}

function renderArea(clientHeight = 0, scrollHeight = 0) {
  const ref = createRef<HTMLDivElement>();
  const view = render(
    <ScrollArea ref={ref} className="overflow-y-auto">
      <button type="button">row</button>
    </ScrollArea>,
  );
  const scroll = ref.current!;
  if (clientHeight || scrollHeight) setMetrics(scroll, clientHeight, scrollHeight);
  return { view, scroll, wrapper: scroll.parentElement! };
}

function advance(ms: number) {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

function overlayOf(view: ReturnType<typeof render>) {
  return view.container.querySelector<HTMLElement>("[data-mino-scrollbar]");
}

function thumbOf(view: ReturnType<typeof render>) {
  return view.container.querySelector<HTMLElement>("[data-mino-scrollbar-thumb]");
}

function pointerEvent(type: string, clientY: number, button = 0, clientX = 0) {
  const event = new MouseEvent(type, {
    bubbles: true,
    cancelable: true,
    button,
    clientY,
    clientX,
  });
  Object.defineProperty(event, "pointerId", { value: 1 });
  return event;
}

function setThumbRect(
  el: HTMLElement,
  rect: { left: number; right: number; top: number; bottom: number },
) {
  Object.defineProperty(el, "getBoundingClientRect", {
    configurable: true,
    value: () => ({
      x: rect.left,
      y: rect.top,
      left: rect.left,
      right: rect.right,
      top: rect.top,
      bottom: rect.bottom,
      width: rect.right - rect.left,
      height: rect.bottom - rect.top,
      toJSON: () => ({}),
    }),
  });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("ScrollArea", () => {
  it("keeps the original element, props and ref", () => {
    const listRef = createRef<HTMLUListElement>();
    const onKeyDown = vi.fn();
    const view = render(
      <ScrollArea
        as="ul"
        ref={listRef}
        id="results"
        role="listbox"
        aria-label="结果"
        className="overflow-y-auto"
        onKeyDown={onKeyDown}
      >
        <li role="option">a</li>
      </ScrollArea>,
    );
    const list = view.getByRole("listbox", { name: "结果" });
    expect(list.tagName).toBe("UL");
    expect(listRef.current).toBe(list);
    expect(list.id).toBe("results");
    expect(list.className).toContain("overflow-y-auto");
    expect(list.className).toContain("mino-scrollbar-hidden");
    fireEvent.keyDown(list, { key: "ArrowDown" });
    expect(onKeyDown).toHaveBeenCalledTimes(1);
  });

  it("renders no overlay while content fits and sizes the thumb when it overflows", () => {
    const { view, scroll } = renderArea();
    expect(scroll.className).toContain("mino-scrollbar-hidden");

    setMetrics(scroll, 200, 200);
    fireEvent.scroll(scroll);
    advance(16);
    expect(overlayOf(view)).toBeNull();

    setMetrics(scroll, 200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const overlay = overlayOf(view)!;
    expect(overlay.getAttribute("data-visible")).toBe("true");
    expect(overlay.className).toContain("motion-reduce:transition-none");
    expect(thumbOf(view)!.style.height).toBe("39.2px");
    expect(thumbOf(view)!.style.transform).toBe("translateY(0px)");

    setMetrics(scroll, 200, 200);
    fireEvent.scroll(scroll);
    advance(16);
    expect(overlayOf(view)).toBeNull();
  });

  it("updates the thumb position as the content scrolls", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    scroll.scrollTop = 400;
    fireEvent.scroll(scroll);
    advance(16);
    expect(thumbOf(view)!.style.transform).toBe("translateY(78.4px)");
  });

  it("shows on hover, stays while hovered, and hides after the pointer leaves", () => {
    const { view, scroll, wrapper } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    advance(800);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
    expect(thumbOf(view)!.className).toContain("pointer-events-none");

    fireEvent.pointerEnter(wrapper);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("true");
    const shownThumb = thumbOf(view)!;
    expect(shownThumb.className.split(/\s+/)).toContain("pointer-events-none");
    expect(shownThumb.className.split(/\s+/)).not.toContain("pointer-events-auto");
    advance(2000);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("true");

    fireEvent.pointerLeave(wrapper);
    advance(799);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("true");
    advance(1);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
  });

  it("does not stay visible while keyboard focus remains", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    advance(800);
    fireEvent.focusIn(view.getByRole("button", { name: "row" }));
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("true");
    advance(800);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
  });

  it("remeasures when content is added", async () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    expect(thumbOf(view)!.style.height).toBe("39.2px");
    await act(async () => {
      setMetrics(scroll, 200, 500);
      scroll.appendChild(document.createElement("span"));
      await Promise.resolve();
    });
    advance(16);
    expect(thumbOf(view)!.style.height).toBe("78.4px");
  });

  it("drags the thumb, clamps at both ends, and hides after release", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const handle = thumbOf(view)!;
    setThumbRect(handle, { left: 0, right: 12, top: 0, bottom: 100 });

    fireEvent(scroll, pointerEvent("pointerdown", 0));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    expect(scroll.scrollTop).toBeCloseTo(400);
    advance(16);
    expect(handle.style.transform).toBe("translateY(78.4px)");
    advance(1000);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("true");

    fireEvent(handle, pointerEvent("pointermove", 1e6));
    expect(scroll.scrollTop).toBe(800);
    fireEvent(handle, pointerEvent("pointermove", -1e6));
    expect(scroll.scrollTop).toBe(0);
    fireEvent(handle, pointerEvent("pointerup", -1e6));
    advance(800);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
  });

  it("keeps the visible thumb out of pointer hit-testing", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const overlay = overlayOf(view)!;
    const handle = thumbOf(view)!;
    expect(overlay.className.split(/\s+/)).toContain("pointer-events-none");
    expect(handle.className.split(/\s+/)).toContain("pointer-events-none");
    expect(handle.className.split(/\s+/)).not.toContain("pointer-events-auto");
    const wheel = new WheelEvent("wheel", { bubbles: true, cancelable: true, deltaY: 40 });
    scroll.dispatchEvent(wheel);
    expect(wheel.defaultPrevented).toBe(false);
  });

  it("ends a drag when the pointer capture is lost", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    setThumbRect(thumbOf(view)!, { left: 0, right: 12, top: 0, bottom: 100 });

    fireEvent(scroll, pointerEvent("pointerdown", 0));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    expect(scroll.scrollTop).toBeCloseTo(400);
    fireEvent(scroll, pointerEvent("lostpointercapture", 0));
    const stoppedAt = scroll.scrollTop;
    fireEvent(scroll, pointerEvent("pointermove", 200));
    expect(scroll.scrollTop).toBe(stoppedAt);
    advance(800);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
  });

  it("ends a drag when the window blurs", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    setThumbRect(thumbOf(view)!, { left: 0, right: 12, top: 0, bottom: 100 });

    fireEvent(scroll, pointerEvent("pointerdown", 0));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    expect(scroll.scrollTop).toBeCloseTo(400);
    act(() => {
      window.dispatchEvent(new Event("blur"));
    });
    advance(800);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
  });

  it("ignores non-primary drag presses", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    setThumbRect(thumbOf(view)!, { left: 0, right: 12, top: 0, bottom: 100 });
    fireEvent(scroll, pointerEvent("pointerdown", 0, 1));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    expect(scroll.scrollTop).toBe(0);
  });

  it("ends a drag on pointercancel", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    setThumbRect(thumbOf(view)!, { left: 0, right: 12, top: 0, bottom: 100 });
    fireEvent(scroll, pointerEvent("pointerdown", 0));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    fireEvent(scroll, pointerEvent("pointercancel", 78.4));
    advance(800);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("false");
  });

  it("leaves presses outside the visible thumb to the content", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    setThumbRect(thumbOf(view)!, { left: 0, right: 12, top: 100, bottom: 200 });
    fireEvent(scroll, pointerEvent("pointerdown", 0));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    expect(scroll.scrollTop).toBe(0);
  });

  it("remeasures when a child's text changes", async () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const text = scroll.querySelector("button")!.firstChild as Text;
    await act(async () => {
      setMetrics(scroll, 200, 500);
      text.data = "row row row";
      await Promise.resolve();
    });
    advance(16);
    expect(thumbOf(view)!.style.height).toBe("78.4px");
  });

  it("remeasures when a child's attribute changes", async () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const child = scroll.querySelector("button")!;
    await act(async () => {
      setMetrics(scroll, 200, 500);
      child.setAttribute("hidden", "");
      await Promise.resolve();
    });
    advance(16);
    expect(thumbOf(view)!.style.height).toBe("78.4px");
  });

  it("does not re-render when scroll metrics stay the same", () => {
    const ref = createRef<HTMLDivElement>();
    let renders = 0;
    const view = render(
      <Profiler id="scroll-area" onRender={() => { renders += 1; }}>
        <ScrollArea ref={ref} className="overflow-y-auto">
          <button type="button">row</button>
        </ScrollArea>
      </Profiler>,
    );
    const scroll = ref.current!;
    setMetrics(scroll, 200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    expect(overlayOf(view)!.getAttribute("data-visible")).toBe("true");
    const settled = renders;
    fireEvent.scroll(scroll);
    advance(16);
    expect(renders).toBe(settled);
  });

  it("reattaches listeners when as changes", () => {
    const divRef = createRef<HTMLDivElement>();
    const ulRef = createRef<HTMLUListElement>();
    const view = render(
      <ScrollArea ref={divRef}>
        <button type="button">row</button>
      </ScrollArea>,
    );
    expect(divRef.current?.tagName).toBe("DIV");
    view.rerender(
      <ScrollArea as="ul" ref={ulRef}>
        <li>row</li>
      </ScrollArea>,
    );
    const list = ulRef.current!;
    expect(list.tagName).toBe("UL");
    setMetrics(list, 200, 1000);
    fireEvent.scroll(list);
    advance(16);
    expect(overlayOf(view)).not.toBeNull();
  });

  it("calls a callback ref's cleanup on unmount", () => {
    const cleanup = vi.fn();
    let current: ScrollElement | null = null;
    const ref = (node: ScrollElement | null) => {
      if (node) current = node;
      return cleanup;
    };
    const view = render(
      <ScrollArea ref={ref}>
        <button type="button">row</button>
      </ScrollArea>,
    );
    expect(current).not.toBeNull();
    view.unmount();
    expect(cleanup).toHaveBeenCalledTimes(1);
  });

  it("passes null to a callback ref with no cleanup on unmount", () => {
    const calls: Array<ScrollElement | null> = [];
    const ref = (node: ScrollElement | null) => {
      calls.push(node);
    };
    const view = render(
      <ScrollArea ref={ref}>
        <button type="button">row</button>
      </ScrollArea>,
    );
    view.unmount();
    expect(calls.at(-1)).toBeNull();
  });

  it("stops reacting to events and disconnects observers after unmount", () => {
    const disconnect = vi.spyOn(MutationObserver.prototype, "disconnect");
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const raf = vi.spyOn(globalThis, "requestAnimationFrame");
    view.unmount();
    fireEvent.scroll(scroll);
    expect(raf).not.toHaveBeenCalled();
    expect(disconnect).toHaveBeenCalled();
  });

  it("types the ref by the as value", () => {
    const valid = (
      <ScrollArea as="ul" ref={createRef<HTMLUListElement>()}>
        <li>row</li>
      </ScrollArea>
    );
    expect(valid).toBeTruthy();

    // @ts-expect-error a div ref is not valid with as="ul"
    const invalid = <ScrollArea as="ul" ref={createRef<HTMLDivElement>()}><li>row</li></ScrollArea>;
    expect(invalid).toBeTruthy();
  });
});
