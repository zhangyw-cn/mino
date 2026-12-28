import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
  type Ref,
} from "react";
import {
  scrollbarGeometry,
  scrollTopAfterThumbDrag,
  type ScrollbarGeometry,
} from "./scrollbar-geometry";

const HIDE_DELAY_MS = 800;
const TRACK_INSET = 2;

type ScrollElement = HTMLDivElement | HTMLUListElement;

type DragState = {
  pointerId: number;
  startY: number;
  startScrollTop: number;
};

type ScrollAreaSharedProps = {
  wrapperClassName?: string;
  className?: string;
  children: ReactNode;
};

type ScrollAreaDivProps = ScrollAreaSharedProps & {
  as?: "div";
  ref?: Ref<HTMLDivElement>;
} & Omit<ComponentPropsWithoutRef<"div">, "children" | "className" | "ref">;

type ScrollAreaUlProps = ScrollAreaSharedProps & {
  as: "ul";
  ref?: Ref<HTMLUListElement>;
} & Omit<ComponentPropsWithoutRef<"ul">, "children" | "className" | "ref">;

export type ScrollAreaProps = ScrollAreaDivProps | ScrollAreaUlProps;

export function ScrollArea({
  as = "div",
  wrapperClassName,
  className,
  children,
  ref,
  ...rest
}: ScrollAreaProps) {
  const wrapperRef = useRef<HTMLDivElement>(null);
  const scrollRef = useRef<ScrollElement | null>(null);
  const externalRef = ref as unknown as Ref<ScrollElement> | undefined;
  const thumbRef = useRef<HTMLDivElement>(null);
  const hoveredRef = useRef(false);
  const dragRef = useRef<DragState | null>(null);
  const hideTimerRef = useRef<number | null>(null);
  const measureFrameRef = useRef<number | null>(null);
  const geometryRef = useRef<ScrollbarGeometry>({ visible: false, top: 0, height: 0 });
  const shownRef = useRef(false);

  const [shown, setShown] = useState(false);
  const [geometry, setGeometry] = useState<ScrollbarGeometry>({
    visible: false,
    top: 0,
    height: 0,
  });

  const updateShown = useCallback((next: boolean) => {
    if (shownRef.current === next) return;
    shownRef.current = next;
    setShown(next);
  }, []);

  const setScrollRef = useCallback(
    (node: ScrollElement | null) => {
      scrollRef.current = node;
      if (typeof externalRef === "function") {
        const cleanup = externalRef(node);
        return () => {
          scrollRef.current = null;
          if (typeof cleanup === "function") cleanup();
          else externalRef(null);
        };
      }
      if (externalRef) externalRef.current = node;
      return () => {
        scrollRef.current = null;
        if (externalRef) externalRef.current = null;
      };
    },
    [externalRef],
  );

  const clearHideTimer = useCallback(() => {
    if (hideTimerRef.current !== null) {
      window.clearTimeout(hideTimerRef.current);
      hideTimerRef.current = null;
    }
  }, []);

  const scheduleHide = useCallback(() => {
    clearHideTimer();
    if (hoveredRef.current || dragRef.current) return;
    hideTimerRef.current = window.setTimeout(() => {
      hideTimerRef.current = null;
      if (!hoveredRef.current && !dragRef.current) updateShown(false);
    }, HIDE_DELAY_MS);
  }, [clearHideTimer, updateShown]);

  const measure = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const clientHeight = el.clientHeight;
    const next = scrollbarGeometry({
      scrollTop: el.scrollTop,
      scrollHeight: el.scrollHeight,
      clientHeight,
      trackHeight: Math.max(0, clientHeight - TRACK_INSET * 2),
    });
    const previous = geometryRef.current;
    if (
      previous.visible !== next.visible ||
      previous.top !== next.top ||
      previous.height !== next.height
    ) {
      geometryRef.current = next;
      setGeometry(next);
    }
    if (!next.visible) {
      clearHideTimer();
      updateShown(false);
    } else if (hoveredRef.current || dragRef.current) {
      updateShown(true);
    }
  }, [clearHideTimer, updateShown]);

  const scheduleMeasure = useCallback(() => {
    if (measureFrameRef.current !== null) return;
    measureFrameRef.current = requestAnimationFrame(() => {
      measureFrameRef.current = null;
      measure();
    });
  }, [measure]);

  const onWrapperPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.button !== 0 || dragRef.current || !shownRef.current) return;
    const thumb = thumbRef.current;
    const scroll = scrollRef.current;
    if (!thumb || !scroll) return;
    const rect = thumb.getBoundingClientRect();
    if (
      event.clientX < rect.left ||
      event.clientX > rect.right ||
      event.clientY < rect.top ||
      event.clientY > rect.bottom
    ) {
      return;
    }
    event.preventDefault();
    dragRef.current = {
      pointerId: event.pointerId,
      startY: event.clientY,
      startScrollTop: scroll.scrollTop,
    };
    event.currentTarget.setPointerCapture?.(event.pointerId);
    clearHideTimer();
    updateShown(true);
  };

  const onWrapperPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    const scroll = scrollRef.current;
    if (!drag || !scroll || event.pointerId !== drag.pointerId) return;
    const trackHeight = Math.max(0, scroll.clientHeight - TRACK_INSET * 2);
    scroll.scrollTop = scrollTopAfterThumbDrag({
      startScrollTop: drag.startScrollTop,
      deltaY: event.clientY - drag.startY,
      scrollHeight: scroll.scrollHeight,
      clientHeight: scroll.clientHeight,
      trackHeight,
    });
    scheduleMeasure();
    clearHideTimer();
    updateShown(true);
  };

  const onWrapperPointerEnd = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (!drag || event.pointerId !== drag.pointerId) return;
    dragRef.current = null;
    event.currentTarget.releasePointerCapture?.(event.pointerId);
    scheduleHide();
  };

  const onWrapperLostPointerCapture = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (!drag || event.pointerId !== drag.pointerId) return;
    dragRef.current = null;
    scheduleHide();
  };

  useEffect(() => {
    const wrapper = wrapperRef.current;
    const scroll = scrollRef.current;
    if (!wrapper || !scroll) return;

    const onPointerEnter = () => {
      hoveredRef.current = true;
      clearHideTimer();
      updateShown(true);
    };
    const onPointerLeave = () => {
      hoveredRef.current = false;
      scheduleHide();
    };
    const onScroll = () => {
      scheduleMeasure();
      clearHideTimer();
      updateShown(true);
      scheduleHide();
    };
    const onFocusIn = () => {
      clearHideTimer();
      updateShown(true);
      scheduleHide();
    };
    const onWindowBlur = () => {
      if (!dragRef.current) return;
      dragRef.current = null;
      scheduleHide();
    };

    wrapper.addEventListener("pointerenter", onPointerEnter);
    wrapper.addEventListener("pointerleave", onPointerLeave);
    scroll.addEventListener("scroll", onScroll, { passive: true });
    scroll.addEventListener("focusin", onFocusIn);
    window.addEventListener("blur", onWindowBlur);

    const resizeObserver =
      typeof ResizeObserver === "undefined"
        ? null
        : new ResizeObserver(() => scheduleMeasure());
    resizeObserver?.observe(scroll);

    const mutationObserver =
      typeof MutationObserver === "undefined"
        ? null
        : new MutationObserver(() => scheduleMeasure());
    mutationObserver?.observe(scroll, {
      childList: true,
      subtree: true,
      characterData: true,
      attributes: true,
    });

    measure();

    return () => {
      wrapper.removeEventListener("pointerenter", onPointerEnter);
      wrapper.removeEventListener("pointerleave", onPointerLeave);
      scroll.removeEventListener("scroll", onScroll);
      scroll.removeEventListener("focusin", onFocusIn);
      window.removeEventListener("blur", onWindowBlur);
      resizeObserver?.disconnect();
      mutationObserver?.disconnect();
    };
  }, [as, clearHideTimer, measure, scheduleHide, scheduleMeasure, updateShown]);

  useEffect(
    () => () => {
      clearHideTimer();
      if (measureFrameRef.current !== null) {
        cancelAnimationFrame(measureFrameRef.current);
        measureFrameRef.current = null;
      }
    },
    [clearHideTimer],
  );

  const wrapperClasses = wrapperClassName ? `group relative ${wrapperClassName}` : "group relative";
  const scrollClasses = className
    ? `mino-scrollbar-hidden ${className}`
    : "mino-scrollbar-hidden";

  const overlay = geometry.visible ? (
    <div
      data-mino-scrollbar=""
      aria-hidden="true"
      data-visible={shown ? "true" : "false"}
      className={`pointer-events-none absolute inset-y-[2px] right-0 z-10 w-3 transition-opacity duration-150 motion-reduce:transition-none ${
        shown ? "opacity-100" : "opacity-0"
      }`}
    >
      <div
        ref={thumbRef}
        data-mino-scrollbar-thumb=""
        className={`pointer-events-none absolute top-0 right-0 w-3 touch-none ${
          shown ? "pointer-coarse:pointer-events-auto" : ""
        }`}
        style={{
          height: `${geometry.height}px`,
          transform: `translateY(${geometry.top}px)`,
        }}
      >
        <div
          aria-hidden="true"
          className="absolute inset-y-0 right-[2px] w-[6px] rounded-[3px] bg-[var(--mino-scrollbar-thumb)] transition-colors duration-150 group-hover:bg-[var(--mino-scrollbar-thumb-hover)] group-active:bg-[var(--mino-scrollbar-thumb-hover)] motion-reduce:transition-none"
        />
      </div>
    </div>
  ) : null;

  if (as === "ul") {
    return (
      <div
        ref={wrapperRef}
        className={wrapperClasses}
        onPointerDown={onWrapperPointerDown}
        onPointerMove={onWrapperPointerMove}
        onPointerUp={onWrapperPointerEnd}
        onPointerCancel={onWrapperPointerEnd}
        onLostPointerCapture={onWrapperLostPointerCapture}
      >
        <ul {...(rest as ComponentPropsWithoutRef<"ul">)} ref={setScrollRef} className={scrollClasses}>
          {children}
        </ul>
        {overlay}
      </div>
    );
  }

  return (
    <div
      ref={wrapperRef}
      className={wrapperClasses}
      onPointerDown={onWrapperPointerDown}
      onPointerMove={onWrapperPointerMove}
      onPointerUp={onWrapperPointerEnd}
      onPointerCancel={onWrapperPointerEnd}
      onLostPointerCapture={onWrapperLostPointerCapture}
    >
      <div
        {...(rest as ComponentPropsWithoutRef<"div">)}
        ref={setScrollRef}
        className={scrollClasses}
      >
        {children}
      </div>
      {overlay}
    </div>
  );
}
