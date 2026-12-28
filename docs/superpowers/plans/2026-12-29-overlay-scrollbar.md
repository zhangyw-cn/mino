# Overlay Scrollbar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the native vertical scrollbars in the workbench with a narrow, theme-token-colored overlay thumb that stays hidden until the pointer is over the scroll area, the area scrolls, or keyboard focus enters it.

**Architecture:** A small reusable `ScrollArea` wraps an existing scroll element (`div` or `ul`) in a relative container and draws a 12px hit strip with a 6px visible thumb over it. Pure functions own the thumb geometry; the component hides the native scrollbar, observes scroll/resize/content changes, and manages visibility timing. Drag handling updates the wrapped element's native `scrollTop`, so wheel, keyboard, and assistive scrolling still use the browser.

**Tech Stack:** React 19, Tailwind v4, TypeScript, vitest + Testing Library, CSS custom properties in `web/src/styles/index.css`.

**Spec:** `docs/superpowers/specs/2026-12-29-overlay-scrollbar-design.md`

## Global Constraints

- No new dependencies.
- Colors come only from the token blocks in `web/src/styles/index.css`; no hex/rgb/hsl literals in `web/src`. `no-raw-color.test.ts` must stay green.
- New scrollbar tokens are defined in both `:root` and `[data-theme="light"]`; add them to `THEME_TOKENS` in `interactive-variants.test.tsx`.
- Visible thumb 6px wide, minimum 24px long, 2px from the right/top/bottom edges, 12px pointer grab strip, no visible track.
- Hidden until pointer is in the scroll area, a scroll/focus event has happened, or the thumb is being dragged; once the pointer leaves and nothing else is active, the 800ms hide timer starts; fade 150ms; no fade under `prefers-reduced-motion`.
- Hidden overlay must not intercept pointer events.
- Do not change native scroll behavior, keyboard handling, listener/tab/role semantics, or the original element's tag/ref/props.
- Do not touch preview iframe documents, code blocks, tables, or Mermaid diagrams.
- Applied to four places only: explorer/settings sidebar, search results, settings reading column, Quick Open list.
- Each task commits its own change; rebuild the embedded UI in the last task.

## Review Focus

- Content height changes while the scroll area is open (expanding folders, refreshed search results): the thumb length and overflow state must update without a new user event. Covered by the mutation test in Task 3.
- Dragging the thumb past either end must clamp and not jump; releasing must restore the idle hide timer. Covered by the drag test in Task 4.
- No overflow before and overflow later (or the reverse): no stray overlay should render, and a hidden thumb must not intercept clicks. Covered by the overflow and pointer-events assertions in Task 3.
- Wrapping a `ul` must keep its tag, `role`, `ref`, and keyboard handler; Quick Open and search keyboard navigation must still work. Covered by the ref/props test in Task 3 and adoption tests in Tasks 6 and 8.
- Hover, focus, and idle timing: focus must show the thumb once, not keep it visible while focus stays; leaving after hover must hide after 800ms. Covered by the timer tests in Task 3.

## Post-review amendments (2026-12-29)

The final review and the follow-up fix pass changed these details after the tasks below were first written. Where a task step below conflicts, the current code, tests, and this section win.

- Fine-pointer devices: the thumb strip stays `pointer-events: none`; drag starts by hit-testing the visible thumb rect on the wrapper, so native wheel/trackpad scrolling reaches the scroll element. Coarse-pointer devices keep the thumb pointer-interactive while shown (`touch-action: none`) so touch dragging still works.
- A drag ends on `pointerup`, `pointercancel`, `lostpointercapture`, or window blur. Only a primary-button press inside the visible thumb rect starts a drag.
- Forwarded callback refs get their cleanup function forwarded; a ref without cleanup still receives `null`. The mount effect reattaches listeners when `as` changes.
- Mutation observation also covers `characterData` and attributes; identical geometry/visibility does not trigger a React render. Props are a discriminated union so `ref` and element props match `as`.
- Spec geometry clarification: the 12px grab strip is flush with the right edge; the visible 6px thumb sits 2px from the right edge (4px transparent left, 2px transparent right). The spec no longer says 3px each side.

---

### Task 1: Thumb Geometry Helpers

**Files:**
- Create: `web/src/components/scrollbar-geometry.ts`
- Create: `web/src/components/scrollbar-geometry.test.ts`

**Interfaces:**
- Produces:
  ```ts
  export const MIN_SCROLLBAR_THUMB = 24;
  export type ScrollbarGeometryInput = {
    scrollTop: number;
    scrollHeight: number;
    clientHeight: number;
    trackHeight: number;
  };
  export type ScrollbarGeometry = { visible: boolean; top: number; height: number };
  export function scrollbarGeometry(input: ScrollbarGeometryInput): ScrollbarGeometry;
  export function scrollTopAfterThumbDrag(input: {
    startScrollTop: number;
    deltaY: number;
    scrollHeight: number;
    clientHeight: number;
    trackHeight: number;
  }): number;
  ```

- [ ] **Step 1: Write the geometry tests**

Create `web/src/components/scrollbar-geometry.test.ts`:

```ts
import { describe, expect, it } from "vitest";
import {
  MIN_SCROLLBAR_THUMB,
  scrollTopAfterThumbDrag,
  scrollbarGeometry,
} from "./scrollbar-geometry";

describe("scrollbarGeometry", () => {
  it("reports nothing when the content fits or there is no track", () => {
    expect(
      scrollbarGeometry({ scrollTop: 0, scrollHeight: 200, clientHeight: 200, trackHeight: 196 }),
    ).toEqual({ visible: false, top: 0, height: 0 });
    expect(
      scrollbarGeometry({ scrollTop: 0, scrollHeight: 200, clientHeight: 0, trackHeight: 0 }),
    ).toEqual({ visible: false, top: 0, height: 0 });
  });

  it("sizes and positions the thumb from the scroll ratio", () => {
    const geometry = scrollbarGeometry({
      scrollTop: 400,
      scrollHeight: 1000,
      clientHeight: 200,
      trackHeight: 196,
    });
    expect(geometry.visible).toBe(true);
    expect(geometry.height).toBeCloseTo(39.2);
    expect(geometry.top).toBeCloseTo(78.4);
  });

  it("keeps the minimum thumb length and clamps it to the track", () => {
    const minimum = scrollbarGeometry({
      scrollTop: 9800,
      scrollHeight: 10000,
      clientHeight: 200,
      trackHeight: 196,
    });
    expect(minimum.height).toBe(MIN_SCROLLBAR_THUMB);
    expect(minimum.top).toBeCloseTo(172);

    const shortTrack = scrollbarGeometry({
      scrollTop: 0,
      scrollHeight: 1000,
      clientHeight: 200,
      trackHeight: 10,
    });
    expect(shortTrack.height).toBe(10);
  });
});

describe("scrollTopAfterThumbDrag", () => {
  it("maps thumb movement back to scroll movement", () => {
    expect(
      scrollTopAfterThumbDrag({
        startScrollTop: 0,
        deltaY: 78.4,
        scrollHeight: 1000,
        clientHeight: 200,
        trackHeight: 196,
      }),
    ).toBeCloseTo(400);
  });

  it("clamps drags to both scroll ends", () => {
    const metrics = { scrollHeight: 1000, clientHeight: 200, trackHeight: 196 };
    expect(scrollTopAfterThumbDrag({ ...metrics, startScrollTop: 0, deltaY: 1e6 })).toBe(800);
    expect(scrollTopAfterThumbDrag({ ...metrics, startScrollTop: 400, deltaY: -1e6 })).toBe(0);
  });

  it("leaves the position alone when there is nothing to scroll", () => {
    expect(
      scrollTopAfterThumbDrag({
        startScrollTop: 50,
        deltaY: 100,
        scrollHeight: 200,
        clientHeight: 200,
        trackHeight: 196,
      }),
    ).toBe(50);
  });
});
```

- [ ] **Step 2: Run the test and see it fail**

Run: `cd web && npx vitest run src/components/scrollbar-geometry.test.ts`
Expected: FAIL — the module `./scrollbar-geometry` cannot be resolved.

- [ ] **Step 3: Implement the helpers**

Create `web/src/components/scrollbar-geometry.ts` with the exported types and functions from the Interfaces block. Use this geometry:

- Hide when `clientHeight <= 0`, `trackHeight <= 0`, or `scrollHeight <= clientHeight + 1`. Otherwise:
  `height = min(trackHeight, max(MIN_SCROLLBAR_THUMB, trackHeight * clientHeight / scrollHeight))`,
  `maxScroll = scrollHeight - clientHeight`,
  `maxTop = trackHeight - height`,
  `top = maxScroll > 0 ? clamp(scrollTop / maxScroll, 0, 1) * maxTop : 0`.
- Drag: if hidden or `maxTop <= 0`, return `startScrollTop`; otherwise return
  `clamp(startScrollTop + deltaY * maxScroll / maxTop, 0, maxScroll)`.

- [ ] **Step 4: Run the geometry tests**

Run: `cd web && npx vitest run src/components/scrollbar-geometry.test.ts`
Expected: PASS (4 tests).

- [ ] **Step 5: Commit**

```bash
git add web/src/components/scrollbar-geometry.ts web/src/components/scrollbar-geometry.test.ts
git commit -m "feat(ui): add overlay scrollbar geometry helpers"
```

---

### Task 2: Scrollbar Tokens and Native Scrollbar Hiding

**Files:**
- Modify: `web/src/styles/index.css`
- Modify: `web/src/styles/interactive-variants.test.tsx`

**Interfaces:**
- Produces CSS tokens `--mino-scrollbar-thumb` and `--mino-scrollbar-thumb-hover` in both theme blocks, and class `.mino-scrollbar-hidden` that removes the native scrollbar.
- Consumes: existing `--mino-fg-subtle` and `--mino-fg-muted` tokens.

- [ ] **Step 1: Write the failing style tests**

In `web/src/styles/interactive-variants.test.tsx`:

1. Add `"--mino-scrollbar-thumb"` and `"--mino-scrollbar-thumb-hover"` to the end of the existing `THEME_TOKENS` array.
2. Add this test inside the describe block:

```tsx
  it("hides native scrollbars for overlay scroll areas", () => {
    expect(indexCss).toMatch(/\.mino-scrollbar-hidden\s*\{[^}]*scrollbar-width:\s*none/);
    expect(indexCss).toMatch(
      /\.mino-scrollbar-hidden::-webkit-scrollbar\s*\{[^}]*display:\s*none/,
    );
  });
```

- [ ] **Step 2: Run the style tests and see them fail**

Run: `cd web && npx vitest run src/styles/interactive-variants.test.tsx src/styles/no-raw-color.test.ts`
Expected: FAIL — the two token names are missing from the theme blocks and the class/rules are missing.

- [ ] **Step 3: Add the tokens and hidden-scrollbar class**

In the `:root` block of `web/src/styles/index.css`, after the existing color tokens, add:

```css
  --mino-scrollbar-thumb: color-mix(in srgb, var(--mino-fg-subtle) 70%, transparent);
  --mino-scrollbar-thumb-hover: color-mix(in srgb, var(--mino-fg-muted) 85%, transparent);
```

In the `[data-theme="light"]` block add:

```css
  --mino-scrollbar-thumb: color-mix(in srgb, var(--mino-fg-subtle) 55%, transparent);
  --mino-scrollbar-thumb-hover: color-mix(in srgb, var(--mino-fg-muted) 80%, transparent);
```

At the end of `@layer components`, add:

```css
  .mino-scrollbar-hidden {
    scrollbar-width: none;
  }

  .mino-scrollbar-hidden::-webkit-scrollbar {
    display: none;
  }
```

- [ ] **Step 4: Run the style tests again**

Run: `cd web && npx vitest run src/styles/interactive-variants.test.tsx src/styles/no-raw-color.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/styles/index.css web/src/styles/interactive-variants.test.tsx
git commit -m "feat(ui): add scrollbar theme tokens and native scrollbar hiding"
```

---

### Task 3: ScrollArea Component (Rendering, Visibility, Geometry, Observers)

**Files:**
- Create: `web/src/components/ScrollArea.tsx`
- Create: `web/src/components/ScrollArea.test.tsx`

**Interfaces:**
- Consumes: `scrollbarGeometry` from `scrollbar-geometry.ts`.
- Produces:
  ```ts
  type ScrollElement = HTMLDivElement | HTMLUListElement;

  export type ScrollAreaProps = Omit<
    ComponentPropsWithoutRef<"div">,
    "children" | "className" | "ref"
  > & {
    as?: "div" | "ul";
    wrapperClassName?: string;
    className?: string;
    children: ReactNode;
    ref?: Ref<ScrollElement>;
  };

  export function ScrollArea(props: ScrollAreaProps): ReactNode;
  ```

  Rendering contract:
  - Wrapper `div` has class `relative` plus `wrapperClassName`.
  - Scroll element is `div` or `ul` per `as`, keeps all forwarded props and `ref`, and gets class `mino-scrollbar-hidden` plus `className`.
  - When overflowing, the wrapper's last child is the overlay: `data-mino-scrollbar`, `aria-hidden="true"`, `data-visible="true"|"false"`, classes `pointer-events-none absolute inset-y-[2px] right-0 z-10 w-3 transition-opacity duration-150 motion-reduce:transition-none` plus `opacity-100` or `opacity-0`.
  - Inside it is the grab strip: `data-mino-scrollbar-thumb`, `group absolute top-0 right-0 w-3 touch-none`, pointer-events `auto` only while visible, inline `height` and `transform: translateY(...)`, containing the 6px visual bar at `right-[2px]` with `bg-[var(--mino-scrollbar-thumb)]`, `hover`/`active` state using `--mino-scrollbar-thumb-hover`, rounded 3px, with `motion-reduce:transition-none`.

- [ ] **Step 1: Write the failing component tests**

Create `web/src/components/ScrollArea.test.tsx`:

```tsx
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
    expect(thumbOf(view)!.className).toContain("pointer-events-auto");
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
});
```

- [ ] **Step 2: Run the tests and see them fail**

Run: `cd web && npx vitest run src/components/ScrollArea.test.tsx`
Expected: FAIL — `ScrollArea` cannot be resolved.

- [ ] **Step 3: Implement `ScrollArea`**

Create `web/src/components/ScrollArea.tsx` with the interfaces and rendering contract above, plus this behavior:

- `HIDE_DELAY_MS = 800`; each measurement uses `trackHeight = Math.max(0, clientHeight - 4)` and `scrollbarGeometry`.
- Merge the forwarded `ref` with an internal ref callback; apply `ref` to the scroll element, not the wrapper.
- Attach native listeners in an effect (not React handler props, so forwarded `onScroll`/`onKeyDown` etc. stay untouched): `pointerenter`/`pointerleave` on the wrapper; `scroll` (with `{ passive: true }`) and `focusin` on the scroll element.
- Visibility state `shown`:
  - `pointerenter`: mark hovered, clear hide timer, `shown = true`.
  - `pointerleave`: unmark hovered; if not dragging, schedule hide in 800ms.
  - `scroll`/`focusin`: clear hide timer, `shown = true`, schedule hide in 800ms unless hovered or dragging.
  - hide timer callback: when neither hovered nor dragging, set `shown = false`.
  - When overflow becomes false, set `shown = false` and clear the timer; when overflow becomes true while hovered or dragging, set `shown = true`.
- Measurement reads `scrollTop`/`scrollHeight`/`clientHeight`, updates overflow + geometry state, and runs after a `requestAnimationFrame` coalesced by a pending-frame ref. Initial mount measures once.
- Observe with `ResizeObserver` (when available) on the scroll element and `MutationObserver` (`childList: true, subtree: true`) on it; both call the coalesced measure. Clean up listeners, observers, timers, and `cancelAnimationFrame` on unmount.
- Render the overlay only while overflow is true; visibility is the `data-visible` attribute and opacity class.
- No color literals: use the token utilities in the class strings above.

- [ ] **Step 4: Run the component and style tests**

Run: `cd web && npx vitest run src/components/ScrollArea.test.tsx src/components/scrollbar-geometry.test.ts src/styles/no-raw-color.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/components/ScrollArea.tsx web/src/components/ScrollArea.test.tsx
git commit -m "feat(ui): add overlay ScrollArea component"
```

---

### Task 4: Thumb Dragging

**Files:**
- Modify: `web/src/components/ScrollArea.tsx`
- Modify: `web/src/components/ScrollArea.test.tsx`

**Interfaces:**
- Consumes: `scrollTopAfterThumbDrag` from `scrollbar-geometry.ts`, and the existing grab strip element from Task 3.
- Produces: dragging changes the scroll element's `scrollTop`; no public API changes.

- [ ] **Step 1: Add the failing drag test**

In `web/src/components/ScrollArea.test.tsx`, add this helper after `thumbOf`:

```tsx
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
```

Append this test inside the describe block:

```tsx
  it("drags the thumb, clamps at both ends, and hides after release", () => {
    const { view, scroll } = renderArea(200, 1000);
    fireEvent.scroll(scroll);
    advance(16);
    const handle = thumbOf(view)!;

    fireEvent(handle, pointerEvent("pointerdown", 0));
    fireEvent(handle, pointerEvent("pointermove", 78.4));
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
```

- [ ] **Step 2: Run the test and see it fail**

Run: `cd web && npx vitest run src/components/ScrollArea.test.tsx`
Expected: FAIL — dragging does not change `scrollTop`.

- [ ] **Step 3: Implement dragging on the grab strip**

In `ScrollArea.tsx`:

- Store `{ pointerId, startY, startScrollTop }` in a drag ref on `pointerdown` of the strip; ignore non-primary buttons. `preventDefault`, call `setPointerCapture?.(pointerId)`, reveal immediately, clear the hide timer.
- On `pointermove`, when the pointer id matches and a drag is active, compute
  `trackHeight = Math.max(0, scroll.clientHeight - 4)` and set `scroll.scrollTop = scrollTopAfterThumbDrag({ ... })`, then schedule a measurement. Keep shown while dragging.
- On `pointerup` / `pointercancel`, end the drag, call `releasePointerCapture?.(pointerId)` when available, and schedule the 800ms hide unless hovered. The grab strip has `touch-action: none` so a touch drag on it does not scroll the page.
- The hide timer and timer callback must not hide while a drag is active; `pointerenter`/`focusin`/`scroll` behavior from Task 3 is otherwise unchanged.
- Call pointer capture methods only when they exist (jsdom has neither).

- [ ] **Step 4: Run the component tests**

Run: `cd web && npx vitest run src/components/ScrollArea.test.tsx`
Expected: PASS (all tests).

- [ ] **Step 5: Commit**

```bash
git add web/src/components/ScrollArea.tsx web/src/components/ScrollArea.test.tsx
git commit -m "feat(ui): drag overlay scrollbar thumbs"
```

---

### Task 5: Apply to the Explorer/Settings Sidebar

**Files:**
- Modify: `web/src/app/WorkbenchApp.tsx:1-50` (add import), `web/src/app/WorkbenchApp.tsx:609-651` (scroll container)
- Modify: `web/src/app/WorkbenchApp.search.test.tsx:66-73`

**Interfaces:**
- Consumes: `ScrollArea` from `../components/ScrollArea` (Task 3).
- Produces: the sidebar scroll container is now the scroll element inside a `ScrollArea`; existing `aside` attributes and the conditional search/explorer layout stay.

- [ ] **Step 1: Add the failing sidebar test**

In the `"lists explorer, search and settings in that order"` test in `WorkbenchApp.search.test.tsx`, after `await view.findByRole("button", { name: "a.md" });`, add:

```tsx
    const treeNav = view.getByRole("navigation", { name: "File tree" });
    expect(treeNav.closest(".mino-scrollbar-hidden")).not.toBeNull();
```

- [ ] **Step 2: Run the app test and see it fail**

Run: `cd web && npx vitest run src/app/WorkbenchApp.search.test.tsx`
Expected: FAIL — the file tree is not inside a `.mino-scrollbar-hidden` element.

- [ ] **Step 3: Wrap the sidebar scroller**

In `WorkbenchApp.tsx`:

- Import `{ ScrollArea }` from `../components/ScrollArea`.
- Replace the inner `div` at lines 609–611 and its closing tag with:

```tsx
            <ScrollArea
              wrapperClassName="min-h-0 flex-1"
              className={`h-full ${sidebarView === "search" ? "flex flex-col" : "overflow-y-auto"}`}
            >
```

Keep everything between the tags unchanged; close with `</ScrollArea>`. Do not move `aria-hidden`/`inert` off the `aside`.

- [ ] **Step 4: Run the sidebar-related app tests**

Run: `cd web && npx vitest run src/app/WorkbenchApp.search.test.tsx src/app/WorkbenchApp.settings.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.search.test.tsx
git commit -m "feat(ui): use overlay scrollbar in the sidebar"
```

---

### Task 6: Apply to Search Results

**Files:**
- Modify: `web/src/features/search/SearchPane.tsx:1-15` (import), `web/src/features/search/SearchPane.tsx:368-405` (results `ul`)
- Modify: `web/src/features/search/SearchPane.test.tsx`

**Interfaces:**
- Consumes: `ScrollArea` with `as="ul"` and forwarded `listRef` (Task 3).
- Produces: the search results `ul` remains the element with `aria-label="搜索结果"`, `listRef`, and its `onKeyDown`; its parent flex sizing moves to the `ScrollArea` wrapper.

- [ ] **Step 1: Add the failing search adoption test**

In `SearchPane.test.tsx`, add a test inside the `SearchPane` describe block:

```tsx
  it("keeps the results list as an overlay scroll area", () => {
    const view = render(
      <SearchPane
        enabled
        onEnable={() => {}}
        onOpenPath={() => {}}
        onOpenSnippet={() => {}}
        focusToken={0}
        query=""
        onQueryChange={() => {}}
      />,
    );
    const list = view.getByRole("list", { name: "搜索结果" });
    expect(list.tagName).toBe("UL");
    expect(list.className).toContain("mino-scrollbar-hidden");
    expect(list.parentElement?.className).toContain("relative");
  });
```

- [ ] **Step 2: Run the search tests and see the new test fail**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`
Expected: FAIL on the new test (the results list has no `.mino-scrollbar-hidden`).

- [ ] **Step 3: Wrap the results list**

In `SearchPane.tsx`:

- Import `{ ScrollArea }` from `../../components/ScrollArea`.
- Replace the `<ul ...>...</ul>` at lines 368–405 with:

```tsx
      <ScrollArea
        as="ul"
        ref={listRef}
        wrapperClassName="min-h-0 flex-1"
        className="h-full overflow-y-auto pb-4"
        aria-label="搜索结果"
        onKeyDown={/* keep the existing handler unchanged */}
      >
        {/* keep the existing children unchanged */}
      </ScrollArea>
```

Move `min-h-0 flex-1` off the `ul` and onto the wrapper; keep the existing `onKeyDown` body and children verbatim.

- [ ] **Step 4: Run the search tests**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/features/search/SearchPane.tsx web/src/features/search/SearchPane.test.tsx
git commit -m "feat(ui): use overlay scrollbar for search results"
```

---

### Task 7: Apply to the Settings Reading Column

**Files:**
- Modify: `web/src/features/settings/SettingsDetail.tsx:1-10` (import), `web/src/features/settings/SettingsDetail.tsx:63-227` (scroll container)
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx:861-881`

**Interfaces:**
- Consumes: `ScrollArea` (Task 3).
- Produces: the content scroller keeps the `@container` reading column inside; the page's `min-h-0 flex-1` moves to the wrapper.

- [ ] **Step 1: Update the structural assertion to the failing expectation**

In the test `"gives the settings nav a clamped track"`, replace:

```tsx
    expect(page.querySelector(":scope > .overflow-y-auto")).toBeTruthy();
```

with:

```tsx
    const scroller = page.querySelector(":scope > div > .mino-scrollbar-hidden");
    expect(scroller?.className).toContain("overflow-y-auto");
```

- [ ] **Step 2: Run the settings test and see it fail**

Run: `cd web && npx vitest run src/app/WorkbenchApp.settings.test.tsx -t "gives the settings nav a clamped track"`
Expected: FAIL — the scroll div is not wrapped and has no `.mino-scrollbar-hidden`.

- [ ] **Step 3: Wrap the reading column**

In `SettingsDetail.tsx`:

- Import `{ ScrollArea }` from `../../components/ScrollArea`.
- Replace the opening `<div className="min-h-0 flex-1 overflow-y-auto">` at line 63 with:

```tsx
      <ScrollArea wrapperClassName="min-h-0 flex-1" className="h-full overflow-y-auto">
```

Replace its matching closing `</div>` at line 227 with `</ScrollArea>`. Keep the inner `@container` div and all content unchanged.

- [ ] **Step 4: Run the settings tests**

Run: `cd web && npx vitest run src/app/WorkbenchApp.settings.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsDetail.tsx web/src/app/WorkbenchApp.settings.test.tsx
git commit -m "feat(ui): use overlay scrollbar in settings"
```

---

### Task 8: Apply to Quick Open

**Files:**
- Modify: `web/src/features/quick-open/QuickOpen.tsx:1-10` (import), `web/src/features/quick-open/QuickOpen.tsx:205-245` (listbox `ul`)
- Modify: `web/src/features/quick-open/QuickOpen.test.tsx`

**Interfaces:**
- Consumes: `ScrollArea` with `as="ul"` (Task 3).
- Produces: the listbox keeps its `id`, `role="listbox"`, `max-height`, rows, and the input's `aria-controls`/`aria-activedescendant`; the wrapper's height follows the `ul` because the `max-height` stays on the `ul`.

- [ ] **Step 1: Add the failing Quick Open adoption test**

In `QuickOpen.test.tsx`, add this test inside the `"QuickOpen"` describe block:

```tsx
  it("keeps the listbox list as an overlay scroll area", () => {
    const view = render(
      <QuickOpen
        open
        fileIndex={fileIndex}
        recents={[]}
        onClose={() => {}}
        onOpen={() => {}}
      />,
    );
    const list = view.getByRole("listbox");
    expect(list.tagName).toBe("UL");
    expect(list.className).toContain("mino-scrollbar-hidden");
    expect(list.parentElement?.className).toContain("relative");
  });
```

- [ ] **Step 2: Run the Quick Open tests and see the new test fail**

Run: `cd web && npx vitest run src/features/quick-open/QuickOpen.test.tsx`
Expected: FAIL on the new test.

- [ ] **Step 3: Wrap the Quick Open list**

In `QuickOpen.tsx`:

- Import `{ ScrollArea }` from `../../components/ScrollArea`.
- Replace the `<ul id={listId} ...>` at line 205 and its closing tag at line 245 with:

```tsx
        <ScrollArea
          as="ul"
          id={listId}
          role="listbox"
          className="max-h-[min(420px,50vh)] overflow-y-auto py-1"
        >
          {/* keep the existing children unchanged */}
        </ScrollArea>
```

Leave `max-h-[min(420px,50vh)]` on the `ul` (it must not move to the wrapper), and keep `role`, `id`, and all rows verbatim.

- [ ] **Step 4: Run the Quick Open tests**

Run: `cd web && npx vitest run src/features/quick-open/QuickOpen.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/features/quick-open/QuickOpen.tsx web/src/features/quick-open/QuickOpen.test.tsx
git commit -m "feat(ui): use overlay scrollbar in Quick Open"
```

---

### Task 9: Full Test Run and Embedded UI Rebuild

**Files:**
- Modify: `internal/ui/dist/**` (generated by the build)

- [ ] **Step 1: Run all frontend tests**

Run: `cd web && npm test`
Expected: PASS for every test file.

- [ ] **Step 2: Build the embedded UI**

Run: `cd web && npm run build`
Expected: success. `git status --short internal/ui` shows changed/added files there; hashed asset names may change.

- [ ] **Step 3: Run the Go tests**

Run: `go test ./... -count=1`
Expected: PASS.

- [ ] **Step 4: Manually check the visible behavior (required when a browser is available)**

Start the app with the built UI and a workspace (`go run ./cmd/mino serve ./example --port 52341`, then open the printed URL), or use the dev server with the backend. In a narrow window with an expanded deep directory:

- No native bright scrollbar appears in the explorer, search results, settings, or Quick Open.
- Hovering the tree shows a narrow thumb; moving the pointer out hides it about 800ms later.
- Wheel/keyboard scrolling and dragging the thumb work; the thumb length shrinks as the tree expands.
- Search, settings, and Quick Open still scroll and keep their keyboard behaviors.
- With reduced motion enabled, the thumb appears/disappears without fading.
- Repeat in a Chromium browser and Firefox (Safari too when available).

- [ ] **Step 5: Commit the rebuilt embedded UI**

```bash
git add internal/ui
git commit -m "chore(ui): rebuild the embed for overlay scrollbars"
```
