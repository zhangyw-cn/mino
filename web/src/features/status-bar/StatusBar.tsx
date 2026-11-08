import { useCallback, useEffect, useRef, useState } from "react";
import {
  isMarkdownPath,
  parsePreviewWidth,
  WIDTH_LABELS,
  previewWidthMessage,
  type PreviewWidth,
} from "../../lib/preview-width";

const WIDTH_OPTIONS: PreviewWidth[] = ["standard", "wide", "full"];

export type StatusBarProps = {
  currentPath: string;
  previewWidth: PreviewWidth;
  widthError: string | null;
  quickOpenOpen: boolean;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  getPreviewWindow: () => Window | null;
};

export function StatusBar({
  currentPath,
  previewWidth,
  widthError,
  quickOpenOpen,
  onPreviewWidthChange,
  getPreviewWindow,
}: StatusBarProps) {
  const wrapRef = useRef<HTMLDivElement>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const showWidth = isMarkdownPath(currentPath);

  const postWidthToPreview = useCallback(
    (width: PreviewWidth) => {
      const frame = getPreviewWindow();
      if (!frame) return;
      try {
        frame.postMessage(previewWidthMessage(width), window.location.origin);
      } catch {
        /* ignore */
      }
    },
    [getPreviewWindow],
  );

  const setPreviewWidth = useCallback(
    (mode: PreviewWidth) => {
      const value = parsePreviewWidth(mode);
      onPreviewWidthChange(value);
      postWidthToPreview(value);
      setMenuOpen(false);
    },
    [onPreviewWidthChange, postWidthToPreview],
  );

  useEffect(() => {
    if (!menuOpen) return;
    function onPointerDown(event: PointerEvent) {
      if (wrapRef.current?.contains(event.target as Node)) return;
      setMenuOpen(false);
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      if (quickOpenOpen) return;
      event.preventDefault();
      event.stopPropagation();
      setMenuOpen(false);
    }
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown, true);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown, true);
    };
  }, [menuOpen, quickOpenOpen]);

  useEffect(() => {
    if (!showWidth) setMenuOpen(false);
  }, [showWidth]);

  return (
    <footer className="flex h-status shrink-0 items-center justify-end gap-2 border-t border-split bg-canvas px-2 text-ui text-fg">
      {showWidth ? (
        <div ref={wrapRef} className="relative">
          <button
            type="button"
            className="mino-status-chip rounded px-1.5 py-0.5"
            aria-expanded={menuOpen}
            aria-haspopup="menu"
            title={widthError ?? undefined}
            onClick={(event) => {
              event.stopPropagation();
              setMenuOpen((open) => !open);
            }}
          >
            {WIDTH_LABELS[previewWidth]}
          </button>
          {menuOpen ? (
            <ul
              role="menu"
              className="absolute bottom-full right-0 mb-1 min-w-[88px] rounded-control border border-split bg-overlay py-1 text-fg shadow-overlay"
            >
              {WIDTH_OPTIONS.map((mode) => {
                const checked = mode === previewWidth;
                return (
                  <li key={mode} role="none">
                    <button
                      type="button"
                      role="menuitemradio"
                      aria-checked={checked}
                      data-md-width={mode}
                      className={
                        "mino-list-row block h-row w-full text-left text-body " +
                        (checked ? "relative pl-7 pr-3" : "px-3")
                      }
                      onClick={(event) => {
                        event.preventDefault();
                        setPreviewWidth(mode);
                      }}
                    >
                      {checked ? (
                        <span
                          aria-hidden="true"
                          className="absolute left-2 top-1/2 -translate-y-1/2 text-caption text-fg"
                        >
                          ✓
                        </span>
                      ) : null}
                      {WIDTH_LABELS[mode]}
                    </button>
                  </li>
                );
              })}
            </ul>
          ) : null}
        </div>
      ) : null}
    </footer>
  );
}
