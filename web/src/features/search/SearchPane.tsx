import { useCallback, useEffect, useRef, useState } from "react";
import { Icon, fileIconName } from "../../components/Icon";
import { ScrollArea } from "../../components/ScrollArea";
import { TreeLines } from "../../components/TreeLines";
import { fetchFulltext } from "../../lib/api";
import {
  formatResultSummary,
  splitRanges,
  splitSearchPath,
  type FulltextResponse,
  type LineLoc,
  type SearchFileResult,
} from "../../lib/fulltext";

const DEBOUNCE_MS = 250;

export function isSearchHotkey(event: KeyboardEvent | React.KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || !event.shiftKey) return false;
  return event.key.toLowerCase() === "f";
}

export type SearchPaneProps = {
  enabled: boolean;
  onEnable: () => void;
  onOpenPath: (path: string) => void;
  onOpenSnippet: (path: string, loc: LineLoc) => void;
  focusToken: number;
  query: string;
  onQueryChange: (next: string) => void;
  /** Bump to re-run the current query (file changes, or the index is still building). */
  refreshToken?: number;
  onEnabledChange?: (enabled: boolean) => void;
};

function SnippetLine({ text, ranges }: { text: string; ranges: [number, number][] }) {
  return (
    <>
      {splitRanges(text, ranges).map((segment, index) =>
        segment.hit ? (
          <mark key={index} className="rounded-sm bg-match text-inherit">
            {segment.text}
          </mark>
        ) : (
          <span key={index}>{segment.text}</span>
        ),
      )}
    </>
  );
}

function FileRow({
  file,
  expanded,
  onToggle,
  onOpen,
  onOpenSnippet,
}: {
  file: SearchFileResult;
  expanded: boolean;
  onToggle: () => void;
  onOpen: () => void;
  onOpenSnippet: (loc: LineLoc) => void;
}) {
  const { name, directory } = splitSearchPath(file.path);
  const directoryRef = useRef<HTMLSpanElement>(null);
  const [collapseDirectoryGap, setCollapseDirectoryGap] = useState(false);
  useEffect(() => {
    const el = directoryRef.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const row = el.parentElement;
    if (!row) return;
    const measure = () => {
      const collapsed = el.clientWidth === 0;
      setCollapseDirectoryGap((prev) => (prev === collapsed ? prev : collapsed));
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(row);
    return () => observer.disconnect();
  }, [directory]);
  return (
    <li>
      <button
        type="button"
        aria-expanded={expanded}
        data-search-row=""
        title={file.path}
        className="mino-list-row relative flex w-full flex-col items-stretch text-left text-body text-fg"
        onClick={onToggle}
      >
        <TreeLines
          depth={0}
          isLast
          ancestorLastFlags={[]}
          showFolderStub={expanded && file.snippets.length > 0}
        />
        <span className="flex h-row min-w-0 items-baseline gap-1 overflow-hidden pr-2" style={{ paddingLeft: 8 }}>
          <Icon name={fileIconName(file.path)} size={16} className="self-center" />
          <span
            className="truncate"
            style={{
              flexGrow: 0,
              flexShrink: 1,
              flexBasis: "auto",
              minWidth: "4.5em",
              lineHeight: "var(--mino-height-row)",
            }}
          >
            {name}
          </span>
          {directory ? (
            <span
              ref={directoryRef}
              className="text-caption text-muted"
              style={{
                maxWidth: "42%",
                minWidth: 0,
                flexGrow: 1,
                flexShrink: 1,
                flexBasis: 0,
                marginLeft: "auto",
                marginRight: collapseDirectoryGap ? -4 : 0,
                overflow: "hidden",
                whiteSpace: "nowrap",
                textOverflow: "ellipsis",
                direction: "rtl",
                textAlign: "right",
              }}
            >
              <span style={{ direction: "ltr", unicodeBidi: "isolate" }}>{directory}</span>
            </span>
          ) : null}
          {file.truncated ? (
            <span
              className="min-w-0 truncate text-caption text-muted"
              style={{
                marginLeft: directory ? undefined : "auto",
                flexGrow: 0,
                flexShrink: 1,
                flexBasis: "auto",
              }}
            >
              仅索引了一部分
            </span>
          ) : null}
          <span
            className="shrink-0 self-center rounded-icon border border-split bg-subtle px-1.5 text-caption text-muted"
            style={{ marginLeft: directory || file.truncated ? undefined : "auto" }}
          >
            {file.matches}
          </span>
        </span>
      </button>
      {expanded ? (
        <ul>
          {file.snippets.map((snippet, index) => (
            <li key={index}>
              <button
                type="button"
                data-search-row=""
                title={snippet.text}
                className="mino-list-row relative flex h-row w-full items-center truncate pr-2 text-left text-ui text-muted"
                style={{ paddingLeft: 24 }}
                onClick={() => {
                  if (snippet.loc) onOpenSnippet(snippet.loc);
                  else onOpen();
                }}
              >
                <TreeLines
                  depth={1}
                  isLast={index === file.snippets.length - 1}
                  ancestorLastFlags={[]}
                  showFolderStub={false}
                />
                <span className="truncate">
                  <SnippetLine text={snippet.text} ranges={snippet.ranges} />
                </span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </li>
  );
}

export function SearchPane({
  enabled,
  onEnable,
  onOpenPath,
  onOpenSnippet,
  focusToken,
  query,
  onQueryChange,
  refreshToken = 0,
  onEnabledChange,
}: SearchPaneProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const disabledRef = useRef<HTMLDivElement>(null);
  const abortRef = useRef<AbortController | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const requestId = useRef(0);
  const composingRef = useRef(false);
  const [response, setResponse] = useState<FulltextResponse | null>(null);
  const [failed, setFailed] = useState(false);
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());

  const run = useCallback((value: string) => {
    if (timerRef.current) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    const id = ++requestId.current;
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    fetchFulltext(value, controller.signal)
      .then((next) => {
        if (requestId.current !== id) return;
        setResponse(next);
        setFailed(false);
        onEnabledChange?.(next.enabled);
      })
      .catch((error) => {
        if (controller.signal.aborted || requestId.current !== id) return;
        console.error("Full-text search failed", error);
        setFailed(true);
      });
  }, [onEnabledChange]);

  const cancelPending = () => {
    if (timerRef.current) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    requestId.current += 1;
    abortRef.current?.abort();
    abortRef.current = null;
  };

  const schedule = (value: string) => {
    if (timerRef.current) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    timerRef.current = setTimeout(() => run(value), DEBOUNCE_MS);
  };

  useEffect(() => {
    if (!enabled || composingRef.current) return;
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => run(query), DEBOUNCE_MS);
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
      timerRef.current = null;
    };
  }, [enabled, query, refreshToken, run]);

  useEffect(() => {
    if (!enabled || !response?.building) return;
    const handle = setInterval(() => {
      if (composingRef.current) return;
      run(query);
    }, 1000);
    return () => clearInterval(handle);
  }, [enabled, query, response?.building, run]);

  useEffect(() => {
    if (focusToken === 0) return;
    if (enabled) {
      inputRef.current?.focus();
      inputRef.current?.select();
      return;
    }
    disabledRef.current?.focus();
  }, [enabled, focusToken]);

  const moveRow = (from: HTMLElement, delta: number) => {
    const rows = [...(listRef.current?.querySelectorAll<HTMLButtonElement>("[data-search-row]") ?? [])];
    const index = rows.indexOf(from as HTMLButtonElement);
    const next = rows[index + delta];
    if (next) next.focus();
    else if (delta < 0) inputRef.current?.focus();
  };

  useEffect(() => {
    return () => abortRef.current?.abort();
  }, []);

  if (!enabled || response?.enabled === false) {
    return (
      <div
        ref={disabledRef}
        className="flex flex-1 flex-col items-start gap-2 p-4 text-body text-fg"
        tabIndex={-1}
      >
        <h2 className="text-body font-semibold text-fg">全文索引未开启</h2>
        <p className="text-ui text-muted">
          开启后，Mino 会在后台为工作区里的 HTML 与 Markdown 建立索引，供这里按内容搜索。
        </p>
        <button
          type="button"
          className="mino-chrome-button h-settings rounded-control border border-line px-2.5 text-ui"
          onClick={onEnable}
        >
          在设置里开启
        </button>
      </div>
    );
  }

  const status = failed ? "搜索失败，请重试" : response ? formatResultSummary(response, query) : "";

  const toggle = (path: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="px-2 py-1">
        <div className="flex h-settings items-center gap-1.5 rounded-control border border-line bg-canvas px-2.5">
          <Icon name="search" size={14} className="shrink-0 text-muted" />
          <input
            ref={inputRef}
            type="search"
            role="searchbox"
            aria-label="搜索内容"
            placeholder="在工作区里搜索"
            autoComplete="off"
            className="min-w-0 flex-1 bg-transparent text-body text-fg outline-none placeholder:text-muted"
            value={query}
            onCompositionStart={() => {
              composingRef.current = true;
              cancelPending();
            }}
            onCompositionEnd={(event) => {
              composingRef.current = false;
              const value = event.currentTarget.value;
              onQueryChange(value);
              schedule(value);
            }}
            onChange={(event) => {
              const native = event.nativeEvent;
              if (!("isComposing" in native && native.isComposing)) composingRef.current = false;
              onQueryChange(event.target.value);
            }}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return;
              if (event.key === "Enter") {
                event.preventDefault();
                run(inputRef.current?.value ?? query);
              } else if (event.key === "ArrowDown") {
                event.preventDefault();
                listRef.current?.querySelector<HTMLButtonElement>("[data-search-row]")?.focus();
              }
            }}
          />
        </div>
      </div>
      <div className="flex h-header shrink-0 items-center px-2 text-caption text-muted">
        {status}
      </div>
      <ScrollArea
        as="ul"
        ref={listRef}
        wrapperClassName="min-h-0 flex-1"
        className="h-full overflow-y-auto pb-4"
        aria-label="搜索结果"
        onKeyDown={(event) => {
          const target = event.target as HTMLElement;
          if (target.tagName !== "BUTTON") return;
          if (event.key === "ArrowDown") {
            event.preventDefault();
            moveRow(target, 1);
          } else if (event.key === "ArrowUp") {
            event.preventDefault();
            moveRow(target, -1);
          } else if (event.key === "Home") {
            event.preventDefault();
            listRef.current?.querySelector<HTMLButtonElement>("[data-search-row]")?.focus();
          } else if (event.key === "End") {
            event.preventDefault();
            const rows = listRef.current?.querySelectorAll<HTMLButtonElement>("[data-search-row]");
            rows?.[rows.length - 1]?.focus();
          } else if (event.key === "Enter" && target.getAttribute("aria-expanded") != null) {
            event.preventDefault();
            const path = target.getAttribute("title");
            if (path) onOpenPath(path);
          }
        }}
      >
        {(response?.results ?? []).map((file) => (
          <FileRow
            key={file.path}
            file={file}
            expanded={!collapsed.has(file.path)}
            onToggle={() => toggle(file.path)}
            onOpen={() => onOpenPath(file.path)}
            onOpenSnippet={(loc) => onOpenSnippet(file.path, loc)}
          />
        ))}
      </ScrollArea>
    </div>
  );
}
