import { createRef } from "react";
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
  const ref = createRef<ScrollElement>();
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

function pointerEvent(type: string, clientY: number) {
  const event = new MouseEvent(type, {
    bubbles: true,
    cancelable: true,
    button: 0,
    clientY,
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

  it("leaves presses outside the visible thumb to the content", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    setThumbRect(thumbOf(view)!, { left: 0, right: 12, top: 100, bottom: 200 });
    fireEvent(scroll, pointerEvent("pointerdown", 0));
    fireEvent(scroll, pointerEvent("pointermove", 78.4));
    expect(scroll.scrollTop).toBe(0);
  });
});
