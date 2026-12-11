import { useCallback, useEffect, useRef, useState } from "react";
import { closeMermaidFullscreen } from "../lib/mermaid-block";
import {
  kindId,
  parsePreviewMessage,
  previewErrorMessage,
  previewReadyMessage,
} from "../lib/preview-session";
import {
  applyPreviewWidth,
  parsePreviewWidthMessage,
} from "../lib/preview-width";
import { ensureHeadingIds, type TocItem } from "../lib/toc";
import { observeMermaidFences } from "./mermaid-viewport";
import { Toc } from "./Toc";

export function encodePath(p: string): string {
  return p.split("/").map(encodeURIComponent).join("/");
}

function postPreview(
  message:
    | ReturnType<typeof previewReadyMessage>
    | ReturnType<typeof previewErrorMessage>
    | null,
) {
  if (!message) return;
  try {
    parent.postMessage(message, window.location.origin);
  } catch {
    /* cross-origin guard */
  }
}

function markExternalLinks(root: ParentNode) {
  root.querySelectorAll("a[href]").forEach((a) => {
    const href = a.getAttribute("href") || "";
    if (/^https?:\/\//i.test(href)) {
      a.setAttribute("target", "_blank");
      a.setAttribute("rel", "noopener noreferrer");
    }
  });
}

type LoadMode = "initial" | "navigate" | "reload";

function mountStaging(content: HTMLElement): HTMLDivElement {
  const staging = document.createElement("div");
  staging.setAttribute("data-md-staging", "");
  staging.className = "markdown-body";
  const style = getComputedStyle(content);
  const padX = (parseFloat(style.paddingLeft) || 0) + (parseFloat(style.paddingRight) || 0);
  staging.style.position = "absolute";
  staging.style.left = "0";
  staging.style.top = "0";
  staging.style.visibility = "hidden";
  staging.style.pointerEvents = "none";
  staging.style.boxSizing = "content-box";
  staging.style.padding = "0";
  staging.style.height = "0";
  staging.style.overflow = "hidden";
  staging.style.width = `${Math.max(0, content.clientWidth - padX)}px`;
  document.body.appendChild(staging);
  return staging;
}

function rememberPreviewSource(path: string, html: string): void {
  (window as Window & { previewSource?: { path: string; html: string } }).previewSource = {
    path,
    html,
  };
}

export function MarkdownViewer({ initialPath }: { initialPath: string }) {
  const [currentPath, setCurrentPath] = useState(initialPath);
  const [contentVersion, setContentVersion] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [tocItems, setTocItems] = useState<TocItem[]>([]);
  const contentRef = useRef<HTMLElement>(null);
  const requestGen = useRef(0);
  const reloadSerial = useRef(0);
  const currentRel = useRef(initialPath);
  const stopEnhanceRef = useRef<(() => void) | null>(null);

  const stopEnhance = useCallback(() => {
    stopEnhanceRef.current?.();
    stopEnhanceRef.current = null;
  }, []);

  const failPathChange = useCallback((rel: string, msg: string) => {
    closeMermaidFullscreen();
    const content = contentRef.current;
    if (content) content.replaceChildren();
    setContentVersion(0);
    setError(msg);
    setCurrentPath(rel);
    currentRel.current = rel;
    setTocItems([]);
    window.scrollTo(0, 0);
    postPreview(previewReadyMessage(rel));
  }, []);

  const startDeferredEnhance = useCallback((content: HTMLElement, gen: number) => {
    let cancelled = false;
    let raf = 0;
    let disconnect = () => {};
    const alive = () => !cancelled && gen === requestGen.current;
    const cancel = () => {
      cancelled = true;
      if (raf) cancelAnimationFrame(raf);
      disconnect();
    };
    raf = requestAnimationFrame(() => {
      if (!alive()) return;
      disconnect = observeMermaidFences({
        container: content,
        gen,
        currentGen: () => requestGen.current,
        loadRenderer: async () => {
          const mod = await import("./MermaidBlock");
          return {
            renderFence: (code, fenceGen, currentGen) =>
              mod.renderMermaidFence(code, fenceGen, currentGen),
          };
        },
      });
      if (!alive()) {
        disconnect();
        return;
      }
      void (async () => {
        const prose = await import("./enhance-prose");
        if (!alive()) return;
        const queues = prose.takeProseQueues(content);
        const step = () => {
          if (!alive()) return;
          if (!prose.drainProseFrame(queues)) return;
          raf = requestAnimationFrame(step);
        };
        raf = requestAnimationFrame(step);
      })();
    });
    return cancel;
  }, []);

  const paintFast = useCallback(
    (rel: string, clean: string, gen: number) => {
      const content = contentRef.current;
      if (!content || gen !== requestGen.current) return;
      closeMermaidFullscreen();
      content.innerHTML = clean;
      rememberPreviewSource(rel, clean);
      markExternalLinks(content);
      const headings = Array.from(content.querySelectorAll("h1, h2, h3")) as HTMLElement[];
      setTocItems(ensureHeadingIds(headings));
      setError(null);
      setContentVersion((version) => version + 1);
      setCurrentPath(rel);
      currentRel.current = rel;
      window.scrollTo(0, 0);
      postPreview(previewReadyMessage(rel));
      if (!clean.trim()) return;
      stopEnhanceRef.current = startDeferredEnhance(content, gen);
    },
    [startDeferredEnhance],
  );

  const paintReload = useCallback(
    async (rel: string, clean: string, gen: number, ticket: number) => {
      const isCurrent = () =>
        gen === requestGen.current &&
        ticket === reloadSerial.current &&
        rel === currentRel.current;
      const content = contentRef.current;
      if (!content || !isCurrent()) return;
      const staging = mountStaging(content);
      staging.innerHTML = clean;
      try {
        if (!isCurrent()) return;
        markExternalLinks(staging);
        const prose = await import("./enhance-prose");
        if (!isCurrent()) return;
        for (const block of prose.listCodeBlocks(staging)) prose.highlightCodeBlock(block);
        for (const el of prose.listMathElements(staging)) prose.renderMathElement(el);
        const mermaid = await import("./MermaidBlock");
        if (!isCurrent()) return;
        await mermaid.replaceMermaidBlocksIn(staging, gen, () => requestGen.current);
        if (!isCurrent()) return;
        const live = contentRef.current;
        if (!live) return;
        closeMermaidFullscreen();
        stopEnhance();
        live.replaceChildren(...Array.from(staging.childNodes));
        rememberPreviewSource(rel, clean);
        const headings = Array.from(live.querySelectorAll("h1, h2, h3")) as HTMLElement[];
        setTocItems(ensureHeadingIds(headings));
        setError(null);
        setContentVersion((version) => version + 1);
        setCurrentPath(rel);
        currentRel.current = rel;
        postPreview(previewReadyMessage(rel));
      } finally {
        staging.remove();
      }
    },
    [stopEnhance],
  );

  const loadAndPaint = useCallback(
    async (rel: string, mode: LoadMode) => {
      const isReload = mode === "reload";
      const gen = isReload ? requestGen.current : ++requestGen.current;
      const reloadTicket = isReload ? ++reloadSerial.current : 0;
      if (!isReload) {
        stopEnhance();
        closeMermaidFullscreen();
      }
      let clean: string;
      try {
        const res = await fetch("/api/html/" + encodePath(rel), { cache: "no-store" });
        if (!res.ok) throw new Error("HTTP " + res.status);
        clean = await res.text();
      } catch {
        if (gen !== requestGen.current) return;
        if (isReload) {
          if (reloadTicket !== reloadSerial.current) return;
          if (rel !== currentRel.current) return;
          postPreview(previewErrorMessage(rel));
          return;
        }
        failPathChange(rel, "Failed to load markdown.");
        return;
      }
      if (gen !== requestGen.current) return;
      if (isReload) {
        if (reloadTicket !== reloadSerial.current) return;
        if (rel !== currentRel.current) return;
        await paintReload(rel, clean, gen, reloadTicket);
        return;
      }
      paintFast(rel, clean, gen);
    },
    [failPathChange, paintFast, paintReload, stopEnhance],
  );

  useEffect(() => {
    applyPreviewWidth(document.documentElement, "wide");
  }, []);

  useEffect(() => stopEnhance, [stopEnhance]);

  useEffect(() => {
    void loadAndPaint(initialPath, "initial");
  }, [initialPath, loadAndPaint]);

  useEffect(() => {
    function onMessage(event: MessageEvent) {
      const width = parsePreviewWidthMessage(
        event.data,
        event.origin,
        window.location.origin,
      );
      if (width) {
        applyPreviewWidth(document.documentElement, width);
        return;
      }

      const parsed = parsePreviewMessage(
        event.data,
        event.origin,
        window.location.origin,
      );
      if (!parsed) return;
      if (parsed.type === "preview-navigate") {
        if (kindId(parsed.path) !== "markdown") return;
        void loadAndPaint(parsed.path, "navigate");
        return;
      }
      if (parsed.type === "preview-reload") {
        if (parsed.path !== currentRel.current) return;
        void loadAndPaint(parsed.path, "reload");
      }
    }
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [loadAndPaint]);

  return (
    <>
      <div className="md-layout flex items-start gap-6 mx-auto px-4">
        <main
          id="content"
          ref={contentRef}
          className="markdown-body flex-1 min-w-0"
          data-path={currentPath}
        />
        <Toc items={tocItems} contentVersion={contentVersion} />
      </div>
      {error ? (
        <p id="error" className="error mx-4">
          {error}
        </p>
      ) : null}
    </>
  );
}
