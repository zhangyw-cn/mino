import { useCallback, useEffect, useRef, useState } from "react";
import { Icon, fileIconName } from "../components/Icon";
import { ScrollArea } from "../components/ScrollArea";
import { ExplorerTree } from "../features/explorer/ExplorerTree";
import { useWorkspaceIcon } from "../features/icons/useWorkspaceIcon";
import {
  PreviewPane,
  type PreviewOpenSignal,
  type PreviewPaneHandle,
} from "../features/preview/PreviewPane";
import { QuickOpen, isQuickOpenHotkey } from "../features/quick-open/QuickOpen";
import { SearchPane, isSearchHotkey } from "../features/search/SearchPane";
import { SettingsCategoryList } from "../features/settings/SettingsCategoryList";
import { SettingsDetail } from "../features/settings/SettingsDetail";
import { SettingsSession, type WorkspaceSave } from "../features/settings/SettingsSession";
import { StatusBar } from "../features/status-bar/StatusBar";
import { useWatchEvents } from "../features/watch/useWatchEvents";
import {
  ancestorPaths,
  collectDirPaths,
  fetchConfig,
  fetchLLMSettings,
  fetchMeta,
  fetchTree,
  flattenFiles,
  patchConfig,
  pruneExpandedPaths,
  putLLMSettings,
  type LLMSaveBody,
  type LLMSettings,
  type TreeNode,
  type WorkspaceConfig,
} from "../lib/api";
import {
  clearOpenPath,
  createOpenPathRestore,
  writeOpenPath,
} from "../lib/open-path";
import type { LineLoc } from "../lib/fulltext";
import type { PreviewWidth } from "../lib/preview-width";
import type { SearchLocateRequest } from "../lib/search-locate";

function rememberRecent(recents: string[], path: string) {
  return [path, ...recents.filter((item) => item !== path)].slice(0, 10);
}

function activityButtonClass(selected: boolean) {
  return `mino-icon-button grid h-activity w-activity place-items-center border-l-2 ${
    selected ? "mino-selected border-accent text-strong" : "border-transparent text-muted"
  }`;
}

function sessionStore(): Storage | null {
  try {
    return sessionStorage;
  } catch {
    return null;
  }
}

export type WorkbenchAppProps = {
  onOpenPath?: (path: string) => void;
};

export function WorkbenchApp({ onOpenPath }: WorkbenchAppProps = {}) {
  const commandCenterRef = useRef<HTMLButtonElement>(null);
  const explorerButtonRef = useRef<HTMLButtonElement>(null);
  const searchButtonRef = useRef<HTMLButtonElement>(null);
  const searchPaneRef = useRef<HTMLDivElement>(null);
  const settingsButtonRef = useRef<HTMLButtonElement>(null);
  const settingsPageRef = useRef<HTMLDivElement>(null);
  const sidebarRef = useRef<HTMLElement>(null);
  const previewRef = useRef<PreviewPaneHandle>(null);
  const previewIframeRef = useRef<HTMLIFrameElement | null>(null);
  const openPathRestoreRef = useRef(createOpenPathRestore());
  const openNonceRef = useRef(0);
  const listingRequestId = useRef(0);
  const listingAbortRef = useRef<AbortController | null>(null);
  const { data: iconData, refresh: refreshIcon } = useWorkspaceIcon();

  const [workspaceName, setWorkspaceName] = useState("mino");
  const [watchEnabled, setWatchEnabled] = useState(true);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [treeRoot, setTreeRoot] = useState<TreeNode | null>(null);
  const [fileIndex, setFileIndex] = useState<string[]>([]);
  const [treeStatus, setTreeStatus] = useState<string | null>("Loading files…");
  const [expandedPaths, setExpandedPaths] = useState<Set<string>>(() => new Set([""]));
  const [selectedPath, setSelectedPath] = useState("");
  const [recents, setRecents] = useState<string[]>([]);
  const [quickOpenOpen, setQuickOpenOpen] = useState(false);
  const [quickOpenFocusToken, setQuickOpenFocusToken] = useState(0);
  const [previewWidth, setPreviewWidth] = useState<PreviewWidth>("wide");
  const [widthError, setWidthError] = useState<string | null>(null);
  const [workspace, setWorkspace] = useState<WorkspaceConfig | null>(null);
  const [configError, setConfigError] = useState<string | null>(null);
  const [llm, setLLM] = useState<LLMSettings | null>(null);
  const [llmError, setLLMError] = useState<string | null>(null);
  const [sidebarView, setSidebarView] = useState<"explorer" | "search" | "settings">("explorer");
  const [fulltextEnabled, setFulltextEnabled] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchFocusToken, setSearchFocusToken] = useState(0);
  const [searchRefresh, setSearchRefresh] = useState(0);
  const [settingsFocus, setSettingsFocus] = useState<{
    category: "preview" | "workspace" | "model";
    field: string;
    nonce: number;
  } | null>(null);
  const widthRequest = useRef(0);
  const loadRequest = useRef(0);
  const saveRequest = useRef(0);
  const configPending = useRef(false);
  const llmRequest = useRef(0);
  const llmSaveRequest = useRef(0);
  const llmEpoch = useRef(0);
  const llmSaveTail = useRef<Promise<void>>(Promise.resolve());
  const [openSignal, setOpenSignal] = useState<PreviewOpenSignal>(() => ({
    path: "",
    force: false,
    nonce: 0,
  }));
  const selectedPathRef = useRef(selectedPath);
  selectedPathRef.current = selectedPath;

  const bumpPreviewOpen = useCallback((path: string, force = false) => {
    openNonceRef.current += 1;
    setOpenSignal({
      path,
      force,
      nonce: openNonceRef.current,
    });
  }, []);

  const loadTree = useCallback(async () => {
    listingAbortRef.current?.abort();
    const controller = new AbortController();
    listingAbortRef.current = controller;
    const requestId = ++listingRequestId.current;
    try {
      const root = await fetchTree(controller.signal);
      if (requestId !== listingRequestId.current) return;
      setTreeRoot(root);
      const index = flattenFiles(root, []);
      setFileIndex(index);
      setRecents((prev) => prev.filter((path) => index.includes(path)));
      setTreeStatus(null);

      const dirPaths = collectDirPaths(root);
      const restored = openPathRestoreRef.current(sessionStore(), index);
      setExpandedPaths((prev) => {
        const next = pruneExpandedPaths(prev, dirPaths);
        if (restored) {
          for (const ancestor of ancestorPaths(restored)) next.add(ancestor);
        }
        return next;
      });
      if (restored) {
        setRecents((prev) => rememberRecent(prev, restored));
        setSelectedPath(restored);
        writeOpenPath(sessionStore(), restored);
        bumpPreviewOpen(restored, false);
        onOpenPath?.(restored);
      }
    } catch (error) {
      if (error instanceof Error && error.name === "AbortError") return;
      if (requestId !== listingRequestId.current) return;
      console.error("Failed to load tree", error);
      setTreeStatus("Could not load files.");
    }
  }, [bumpPreviewOpen, onOpenPath]);

  useEffect(() => {
    void loadTree();
    return () => {
      listingAbortRef.current?.abort();
    };
  }, [loadTree]);

  useEffect(() => {
    const controller = new AbortController();
    fetchMeta(controller.signal)
      .then((meta) => {
        const name = meta.name || "mino";
        setWorkspaceName(name);
        setWatchEnabled(meta.watchEnabled);
        setFulltextEnabled(meta.fulltext === true);
        document.title = `${name} · mino`;
      })
      .catch((error) => {
        console.error("Failed to load metadata", error);
        setWatchEnabled(false);
      });
    return () => controller.abort();
  }, []);

  const loadConfig = useCallback(async () => {
    const request = ++loadRequest.current;
    configPending.current = true;
    try {
      const cfg = await fetchConfig();
      if (loadRequest.current !== request) return;
      setWorkspace(cfg);
      if (widthRequest.current === 0) {
        setPreviewWidth(cfg.previewWidth);
      }
      setConfigError(null);
    } catch (error) {
      if (loadRequest.current !== request) return;
      setConfigError(error instanceof Error ? error.message : "无法读取配置");
    } finally {
      if (loadRequest.current === request) configPending.current = false;
    }
  }, []);

  useEffect(() => {
    void loadConfig();
  }, [loadConfig]);

  const changePreviewWidth = useCallback((next: PreviewWidth) => {
    setPreviewWidth(next);
    const request = ++widthRequest.current;
    void patchConfig({ previewWidth: next })
      .then((cfg) => {
        if (widthRequest.current !== request) return;
        setWidthError(null);
        setWorkspace((prev) => prev ?? cfg);
      })
      .catch(() => {
        if (widthRequest.current !== request) return;
        setWidthError("预览宽度未能写入配置");
      });
  }, []);

  const saveWorkspace = useCallback(async (body: WorkspaceSave) => {
    const request = ++saveRequest.current;
    const cfg = await patchConfig(body);
    if (saveRequest.current !== request) return;
    setWorkspace(cfg);
    setFulltextEnabled(cfg.fulltextIndex);
    if (body.icon) {
      try {
        await refreshIcon();
      } catch {
        /* a failed icon refresh must not turn a saved workspace into a failed save */
      }
    }
  }, [refreshIcon]);

  const loadLLM = useCallback(async () => {
    const request = ++llmRequest.current;
    const epoch = llmEpoch.current;
    try {
      const next = await fetchLLMSettings();
      if (llmRequest.current !== request || llmEpoch.current !== epoch) return;
      setLLM(next);
      setLLMError(null);
    } catch (error) {
      if (llmRequest.current !== request || llmEpoch.current !== epoch) return;
      setLLMError(error instanceof Error ? error.message : "无法读取模型配置");
    }
  }, []);

  const saveModel = useCallback((body: LLMSaveBody) => {
    const request = ++llmSaveRequest.current;
    llmEpoch.current += 1;
    const epoch = llmEpoch.current;
    const run = llmSaveTail.current.catch(() => undefined).then(async () => {
      const next = await putLLMSettings(body);
      if (llmSaveRequest.current !== request || llmEpoch.current !== epoch) return;
      llmEpoch.current += 1;
      setLLM(next);
    });
    llmSaveTail.current = run;
    return run;
  }, []);

  const openQuickOpen = useCallback(() => {
    setQuickOpenOpen(true);
    setQuickOpenFocusToken((token) => token + 1);
  }, []);

  const closeQuickOpen = useCallback(() => {
    setQuickOpenOpen(false);
    commandCenterRef.current?.focus();
  }, []);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (isQuickOpenHotkey(event)) {
        event.preventDefault();
        openQuickOpen();
      }
    }
    document.addEventListener("keydown", onKeyDown, true);
    return () => document.removeEventListener("keydown", onKeyDown, true);
  }, [openQuickOpen]);

  const clearPreview = useCallback(() => {
    setSelectedPath("");
    clearOpenPath(sessionStore());
    bumpPreviewOpen("", false);
  }, [bumpPreviewOpen]);

  const handleOpenPath = useCallback(
    (path: string, force = false) => {
      if (!fileIndex.includes(path)) {
        setRecents((prev) => prev.filter((item) => item !== path));
        return;
      }
      setRecents((prev) => rememberRecent(prev, path));
      setSelectedPath(path);
      setExpandedPaths((prev) => {
        const next = new Set(prev);
        for (const ancestor of ancestorPaths(path)) next.add(ancestor);
        return next;
      });
      writeOpenPath(sessionStore(), path);
      bumpPreviewOpen(path, force);
      onOpenPath?.(path);
    },
    [bumpPreviewOpen, fileIndex, onOpenPath],
  );

  const locateNonce = useRef(0);
  const [searchLocate, setSearchLocate] = useState<SearchLocateRequest | null>(null);

  const handleOpenSnippet = useCallback((path: string, loc: LineLoc) => {
    if (!fileIndex.includes(path)) {
      handleOpenPath(path);
      return;
    }
    handleOpenPath(path);
    locateNonce.current += 1;
    setSearchLocate({ path, loc, nonce: locateNonce.current });
  }, [fileIndex, handleOpenPath]);

  const handleOpenPathRef = useRef(handleOpenPath);
  handleOpenPathRef.current = handleOpenPath;
  const clearPreviewRef = useRef(clearPreview);
  clearPreviewRef.current = clearPreview;
  const loadTreeRef = useRef(loadTree);
  loadTreeRef.current = loadTree;

  const onFileEvent = useCallback(
    (kind: "added" | "removed" | "changed", payload: { path: string }) => {
      if (kind === "removed") {
        setRecents((prev) => prev.filter((item) => item !== payload.path));
      }
      setSearchRefresh((token) => token + 1);
      void loadTreeRef.current();
      const current = selectedPathRef.current;
      if (payload.path !== current) return;
      if (kind === "changed") handleOpenPathRef.current(current, true);
      if (kind === "removed") clearPreviewRef.current();
    },
    [],
  );

  const onAssetEvent = useCallback(
    (_kind: "asset-changed" | "asset-removed", payload: { path: string }) => {
      previewRef.current?.noteAssetEvent(payload.path);
    },
    [],
  );

  useWatchEvents({
    onFileEvent,
    onAssetEvent,
  });

  const toggleExpand = useCallback((path: string, expanded: boolean) => {
    setExpandedPaths((prev) => {
      const next = new Set(prev);
      if (expanded) next.add(path);
      else next.delete(path);
      return next;
    });
  }, []);

  const expandAll = useCallback(() => {
    setExpandedPaths(new Set(["", ...collectDirPaths(treeRoot)]));
  }, [treeRoot]);

  const collapseAll = useCallback(() => {
    setExpandedPaths(new Set([""]));
  }, []);

  const collapseSidebar = useCallback(() => {
    setSidebarCollapsed(true);
  }, []);

  const showView = useCallback(
    (view: "explorer" | "search" | "settings") => {
      if (sidebarView === view && !sidebarCollapsed) {
        setSidebarCollapsed(true);
        return;
      }
      if (view === "settings" && sidebarView !== "settings") {
        if (workspace === null && !configPending.current) {
          void loadConfig();
        }
        void loadLLM();
      }
      if (view === "search" && sidebarView !== "search") {
        setSearchFocusToken((token) => token + 1);
      }
      setSidebarView(view);
      setSidebarCollapsed(false);
    },
    [loadConfig, loadLLM, sidebarCollapsed, sidebarView, workspace],
  );

  const revealSearch = useCallback(() => {
    setSearchFocusToken((token) => token + 1);
    setSidebarView("search");
    setSidebarCollapsed(false);
  }, []);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (!isSearchHotkey(event)) return;
      event.preventDefault();
      if (sidebarView === "search" && !sidebarCollapsed) {
        const input = searchPaneRef.current?.querySelector("input");
        if (input && document.activeElement === input) {
          setSidebarCollapsed(true);
          searchButtonRef.current?.focus();
          return;
        }
        revealSearch();
        return;
      }
      revealSearch();
    }
    document.addEventListener("keydown", onKeyDown, true);
    return () => document.removeEventListener("keydown", onKeyDown, true);
  }, [revealSearch, sidebarCollapsed, sidebarView]);

  const getPreviewWindow = useCallback(
    () => previewIframeRef.current?.contentWindow ?? null,
    [],
  );

  const gridCols = sidebarCollapsed
    ? "grid-cols-[var(--mino-height-activity)_0px_1fr]"
    : sidebarView === "settings"
      ? "grid-cols-[var(--mino-height-activity)_clamp(168px,calc(100%-var(--mino-height-activity)-320px),220px)_minmax(0,1fr)]"
      : "grid-cols-[var(--mino-height-activity)_min(var(--mino-sidebar-width),32vw)_1fr]";
  const settingsExpanded = sidebarView === "settings" && !sidebarCollapsed;

  const dirPaths = collectDirPaths(treeRoot);
  const expandAllDisabled =
    Boolean(treeStatus) ||
    dirPaths.length === 0 ||
    dirPaths.every((path) => expandedPaths.has(path));
  const collapseAllDisabled =
    Boolean(treeStatus) ||
    dirPaths.length === 0 ||
    !dirPaths.some((path) => expandedPaths.has(path));

  return (
    <div className="flex h-screen min-w-[528px] flex-col overflow-hidden bg-canvas font-sans text-fg">
      <header className="relative z-10 grid h-titlebar shrink-0 grid-cols-[1fr_auto_1fr] items-center gap-4 border-b border-split bg-canvas px-3">
        <div className="flex min-w-0 items-center gap-2 justify-self-start">
          <span
            className="grid size-4 place-items-center rounded-icon border border-line font-mono text-caption font-bold text-fg"
            aria-hidden
          >
            M
          </span>
          <h1 className="sr-only">{workspaceName}</h1>
        </div>
        <div className="relative w-[min(600px,70vw)] justify-self-center">
          <button
            ref={commandCenterRef}
            type="button"
            title={workspaceName}
            aria-haspopup="dialog"
            aria-expanded={quickOpenOpen}
            className="mino-chrome-button relative flex h-control w-full items-center justify-center overflow-hidden rounded-control border border-line bg-canvas px-6 text-center text-ui text-fg"
            onClick={openQuickOpen}
          >
            <span className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2">
              <Icon name="search" size={14} className="text-muted" />
            </span>
            <span className="block truncate">{workspaceName}</span>
          </button>
          <QuickOpen
            open={quickOpenOpen}
            focusToken={quickOpenFocusToken}
            fileIndex={fileIndex}
            recents={recents}
            onClose={closeQuickOpen}
            onOpen={handleOpenPath}
          />
        </div>
      </header>

      {!watchEnabled ? (
        <div
          className="border-b border-banner-line bg-banner px-3 py-1 text-center text-ui text-banner-fg"
          role="status"
        >
          Live reload unavailable — refresh manually
        </div>
      ) : null}

      <SettingsSession
        active={sidebarView === "settings"}
        focusRequest={settingsFocus}
        workspace={workspace}
        loadError={configError}
        onRetry={() => void loadConfig()}
        onSave={saveWorkspace}
        llm={llm}
        llmError={llmError}
        onLLMRetry={() => void loadLLM()}
        onSaveModel={saveModel}
        iconData={iconData}
      >
        <main className={`grid min-h-0 flex-1 grid-rows-[minmax(0,1fr)] ${gridCols}`}>
          <nav
            className="flex h-full w-activity flex-col border-r border-split bg-canvas"
            aria-label="Activity"
          >
            <button
              ref={explorerButtonRef}
              type="button"
              className={activityButtonClass(sidebarView === "explorer" && !sidebarCollapsed)}
              aria-label="Explorer"
              aria-controls="sidebar"
              aria-expanded={sidebarView === "explorer" && !sidebarCollapsed}
              title="Explorer"
              onClick={() => showView("explorer")}
            >
              <Icon name="explorer" size={20} />
            </button>
            <button
              ref={searchButtonRef}
              type="button"
              className={activityButtonClass(sidebarView === "search" && !sidebarCollapsed)}
              aria-label="搜索"
              aria-controls="sidebar"
              aria-expanded={sidebarView === "search" && !sidebarCollapsed}
              title="搜索（Ctrl+Shift+F）"
              onClick={() => showView("search")}
            >
              <Icon name="search" size={20} />
            </button>
            <button
              ref={settingsButtonRef}
              type="button"
              className={`mt-auto ${activityButtonClass(sidebarView === "settings" && !sidebarCollapsed)}`}
              aria-label="设置"
              aria-controls="sidebar"
              aria-expanded={sidebarView === "settings" && !sidebarCollapsed}
              title="设置"
              onClick={() => showView("settings")}
            >
              <Icon name="settings" size={20} />
            </button>
          </nav>

          <aside
            id="sidebar"
            ref={sidebarRef}
            className={`flex h-full min-h-0 flex-col overflow-hidden border-r border-split bg-subtle ${
              sidebarCollapsed ? "invisible w-0 border-r-0 p-0" : "min-w-0"
            }`}
            aria-label={
              sidebarView === "settings" ? "设置" : sidebarView === "search" ? "搜索" : "Explorer"
            }
            aria-hidden={sidebarCollapsed}
            inert={sidebarCollapsed}
          >
            <div className="flex h-header shrink-0 items-center justify-between px-2 text-caption font-semibold uppercase tracking-[0.04em] text-muted">
              <span>
                {sidebarView === "settings" ? "设置" : sidebarView === "search" ? "搜索" : "Explorer"}
              </span>
              {sidebarView === "explorer" ? (
                <div className="flex items-center">
                  <button
                    type="button"
                    className="mino-icon-button grid size-6 place-items-center rounded-icon text-fg"
                    aria-label="Expand all"
                    title="Expand all"
                    disabled={expandAllDisabled}
                    onClick={expandAll}
                  >
                    <Icon name="expand-all" size={16} />
                  </button>
                  <button
                    type="button"
                    className="mino-icon-button grid size-6 place-items-center rounded-icon text-fg"
                    aria-label="Collapse all"
                    title="Collapse all"
                    disabled={collapseAllDisabled}
                    onClick={collapseAll}
                  >
                    <Icon name="collapse-all" size={16} />
                  </button>
                  <span className="mx-0.5 h-4 w-px bg-split" aria-hidden />
                  <button
                    type="button"
                    className="mino-icon-button grid size-6 place-items-center rounded-icon text-fg"
                    aria-label="Collapse explorer"
                    title="Collapse explorer"
                    onClick={() => {
                      const sidebarHasFocus =
                        sidebarRef.current?.contains(document.activeElement) ?? false;
                      collapseSidebar();
                      if (!sidebarHasFocus) return;
                      explorerButtonRef.current?.focus();
                    }}
                  >
                    <Icon name="collapse" size={16} />
                  </button>
                </div>
              ) : null}
            </div>
            <ScrollArea
              wrapperClassName="min-h-0 flex-1"
              className={`h-full ${sidebarView === "search" ? "flex flex-col" : "overflow-y-auto"}`}
            >
              <div
                ref={searchPaneRef}
                className="flex h-full min-h-0 flex-col"
                hidden={sidebarView !== "search"}
                inert={sidebarView !== "search"}
              >
                <SearchPane
                  enabled={fulltextEnabled}
                  focusToken={searchFocusToken}
                  refreshToken={searchRefresh}
                  query={searchQuery}
                  onQueryChange={setSearchQuery}
                  onOpenPath={handleOpenPath}
                  onOpenSnippet={handleOpenSnippet}
                  onEnabledChange={setFulltextEnabled}
                  onEnable={() => {
                    setSettingsFocus({
                      category: "workspace",
                      field: "fulltext-index",
                      nonce: Date.now(),
                    });
                    showView("settings");
                  }}
                />
              </div>
              {sidebarView === "settings" ? (
                <SettingsCategoryList />
              ) : sidebarView === "explorer" ? (
                <nav className="pb-4" aria-label="File tree">
                  <ExplorerTree
                    root={treeRoot}
                    expandedPaths={expandedPaths}
                    selectedPath={selectedPath}
                    onToggleExpand={toggleExpand}
                    onOpenPath={handleOpenPath}
                    statusMessage={treeStatus}
                  />
                </nav>
              ) : null}
            </ScrollArea>
          </aside>

          <section className="flex h-full min-h-0 min-w-0 flex-col bg-canvas">
            <div
              className="flex min-h-0 flex-1 flex-col"
              hidden={settingsExpanded}
              inert={settingsExpanded}
            >
              <div className="flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg">
                {selectedPath ? (
                  <span className="flex min-w-0 items-center gap-2 truncate">
                    <Icon name={fileIconName(selectedPath)} size={16} />
                    {selectedPath.split("/").join(" / ")}
                  </span>
                ) : (
                  <span className="text-muted">No file selected</span>
                )}
              </div>
              <div className="flex min-h-0 flex-1 flex-col bg-canvas">
                <PreviewPane
                  ref={previewRef}
                  openSignal={openSignal}
                  previewWidth={previewWidth}
                  onQuickOpenHotkey={openQuickOpen}
                  onSearchHotkey={revealSearch}
                  locate={searchLocate}
                  onIframeRef={(node) => {
                    previewIframeRef.current = node;
                  }}
                />
              </div>
            </div>
            {sidebarView === "settings" ? (
              <SettingsDetail
                previewWidth={previewWidth}
                onPreviewWidthChange={changePreviewWidth}
                widthError={widthError}
                concealed={sidebarCollapsed}
                pageRef={settingsPageRef}
                onCollapse={() => {
                  const focusInside =
                    (settingsPageRef.current?.contains(document.activeElement) ?? false) ||
                    (sidebarRef.current?.contains(document.activeElement) ?? false);
                  collapseSidebar();
                  if (!focusInside) return;
                  settingsButtonRef.current?.focus();
                }}
              />
            ) : null}
          </section>
        </main>
      </SettingsSession>

      <StatusBar
        currentPath={selectedPath}
        previewWidth={previewWidth}
        widthError={widthError}
        quickOpenOpen={quickOpenOpen}
        onPreviewWidthChange={changePreviewWidth}
        getPreviewWindow={getPreviewWindow}
      />
    </div>
  );
}
