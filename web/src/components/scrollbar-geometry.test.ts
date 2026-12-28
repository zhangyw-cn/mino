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
