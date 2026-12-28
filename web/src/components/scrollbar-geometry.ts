export const MIN_SCROLLBAR_THUMB = 24;

export type ScrollbarGeometryInput = {
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
  trackHeight: number;
};

export type ScrollbarGeometry = {
  visible: boolean;
  top: number;
  height: number;
};

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

function thumbHeight(scrollHeight: number, clientHeight: number, trackHeight: number) {
  return Math.min(
    trackHeight,
    Math.max(MIN_SCROLLBAR_THUMB, (trackHeight * clientHeight) / scrollHeight),
  );
}

export function scrollbarGeometry({
  scrollTop,
  scrollHeight,
  clientHeight,
  trackHeight,
}: ScrollbarGeometryInput): ScrollbarGeometry {
  if (clientHeight <= 0 || trackHeight <= 0 || scrollHeight <= clientHeight + 1) {
    return { visible: false, top: 0, height: 0 };
  }
  const height = thumbHeight(scrollHeight, clientHeight, trackHeight);
  const maxScroll = scrollHeight - clientHeight;
  const maxTop = trackHeight - height;
  const top = maxScroll > 0 ? clamp(scrollTop / maxScroll, 0, 1) * maxTop : 0;
  return { visible: true, top, height };
}

export function scrollTopAfterThumbDrag({
  startScrollTop,
  deltaY,
  scrollHeight,
  clientHeight,
  trackHeight,
}: {
  startScrollTop: number;
  deltaY: number;
  scrollHeight: number;
  clientHeight: number;
  trackHeight: number;
}): number {
  if (clientHeight <= 0 || trackHeight <= 0 || scrollHeight <= clientHeight + 1) {
    return startScrollTop;
  }
  const height = thumbHeight(scrollHeight, clientHeight, trackHeight);
  const maxTop = trackHeight - height;
  const maxScroll = scrollHeight - clientHeight;
  if (maxTop <= 0 || maxScroll <= 0) return startScrollTop;
  return clamp(startScrollTop + (deltaY * maxScroll) / maxTop, 0, maxScroll);
}
