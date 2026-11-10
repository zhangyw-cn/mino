# Settings Category Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Open settings as a category list in the sidebar and the selected category's fields in the main column, without reloading the preview iframe.

**Architecture:** `SettingsSession` owns the category and the workspace draft. It wraps the workbench `<main>` for the whole app lifetime so `PreviewPane` never remounts; `active` is the session lifetime. `SettingsCategoryList` and `SettingsDetail` render only while settings is the sidebar view. Collapse hides the settings stack and reveals the file stack. Leaving for Explorer deactivates the session and drops the draft.

**Tech Stack:** React 19, TypeScript, Vitest, Testing Library, Tailwind 4.

**Spec:** `docs/superpowers/specs/2026-11-10-settings-category-panel-design.md` (approved 2026-11-10).

## Global Constraints

- Categories are `预览` then `工作区`. A fresh active session selects `预览`.
- `预览` shows preview width only. `工作区` shows name, port, host, ignore, and save.
- Switching categories keeps the workspace draft. Explorer drops it. The next entry selects `预览` and copies the current snapshot.
- Collapse keeps the category and the draft, hides both settings surfaces, and shows the same preview iframe and the path header again.
- Preview width stays workbench state. It is not part of the draft. Collapse, category changes, and Explorer do not revert it.
- A workspace save already in flight is not cancelled. If the session was deactivated before it settles, ignore that completion. If it settles while the session is still active, or after a later activation where the user has not edited, the snapshot effect refills the draft.
- Escape does not change the view, the collapsed flag, the category, or the draft. Quick Open and the status-bar width menu still close on Escape first.
- Activity buttons stay `aria-expanded` and `aria-controls="sidebar"`. They do not use `aria-pressed`. Names stay `Explorer` and `设置`.
- Category buttons use `aria-current="true"` and `mino-selected` for the selected item. They do not use `aria-pressed`.
- Header collapse names stay `Collapse explorer` and `Collapse settings`. Focus still moves to that view's activity button.
- Idle sentence: `重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。`
- Saved sentence: `已保存。重启 mino 后生效。`
- Port error: `端口须为 0 到 65535 的整数`
- Config read error: `无法读取配置`
- Width error: `预览宽度未能写入配置`
- Host warning: `非本机地址会把工作台暴露到网络上。`
- Save body is `{ name, port, host, ignore }` with `previewWidth` omitted. Width writes send only `{ previewWidth }`.
- Do not edit the Go config, the config API, or the config client.
- The worktree has unrelated uncommitted edits. Each commit adds only the paths listed in that step.
- No raw hex or `rgb(` / `hsl(` in `web/src` components. Do not set `data-theme`.

## File structure

- `web/src/features/settings/SettingsSession.tsx` — category, draft, save, snapshot copy, and the `active` lifetime. Exports `WorkspaceSave` and `useSettingsSession`. The provider adds no DOM node.
- `web/src/features/settings/SettingsCategoryList.tsx` — the two category buttons.
- `web/src/features/settings/SettingsDetail.tsx` — settings header and the active category's fields. `concealed` sets `hidden` and `inert` without unmounting.
- `web/src/features/settings/SettingsSession.test.tsx` — field behavior moved off `SettingsPane`, plus category and lifetime cases.
- `web/src/app/WorkbenchApp.tsx` — mount the session around `<main>`, put the list in the sidebar, put the detail in the main column, and hide the file stack while settings is expanded.
- `web/src/app/WorkbenchApp.settings.test.tsx` — shell assertions from the spec.
- `README.md` — settings bullet, status-bar clause, smoke step 7.
- Delete `web/src/features/settings/SettingsPane.tsx` and `web/src/features/settings/SettingsPane.test.tsx` only in Task 2, after `WorkbenchApp` no longer imports them.

Task 1 leaves the running app on `SettingsPane`. Task 2 is the user-visible switch.

---

### Task 1: Settings session, category list, and detail

**Files:**
- Create: `web/src/features/settings/SettingsSession.tsx`
- Create: `web/src/features/settings/SettingsCategoryList.tsx`
- Create: `web/src/features/settings/SettingsDetail.tsx`
- Create: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`

**Interfaces:**
- Consumes: `WorkspaceConfig` from `web/src/lib/api.ts`. `PreviewWidth` and `WIDTH_LABELS` from `web/src/lib/preview-width.ts`.
- Produces:
  - `export type WorkspaceSave = { name: string; port: number; host: string; ignore: string[] }`
  - `export type SettingsCategory = "preview" | "workspace"`
  - `SettingsSession({ active, workspace, loadError, onRetry, onSave, children })`. `active: boolean`. `workspace: WorkspaceConfig | null`. `loadError: string | null`. `onRetry: () => void`. `onSave: (body: WorkspaceSave) => Promise<void>`. `children: ReactNode`.
  - `useSettingsSession()` returns `{ category, setCategory, name, port, host, ignoreText, editName, editPort, editHost, editIgnore, saving, status, save, workspace, loadError, onRetry }`. `editName` and the other editors take `string`. `setCategory` takes `SettingsCategory`. `save` returns `Promise<void>`.
  - `SettingsCategoryList()` with no props. It must be under `SettingsSession`.
  - `SettingsDetail({ previewWidth, onPreviewWidthChange, widthError, concealed })`. `previewWidth: PreviewWidth`. `onPreviewWidthChange: (width: PreviewWidth) => void`. `widthError: string | null`. `concealed: boolean`.

- [ ] **Step 1: Write the failing test**

Create `web/src/features/settings/SettingsSession.test.tsx`:

```tsx
import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { WorkspaceConfig } from "../../lib/api";
import { SettingsCategoryList } from "./SettingsCategoryList";
import { SettingsDetail } from "./SettingsDetail";
import { SettingsSession } from "./SettingsSession";

const workspace: WorkspaceConfig = {
  name: "demo",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "wide",
};

afterEach(() => {
  cleanup();
});

function SessionTree({
  active = true,
  workspace: snapshot = workspace,
  loadError = null,
  widthError = null,
  concealed = false,
  onPreviewWidthChange = () => {},
  onRetry = () => {},
  onSave = () => Promise.resolve(),
}: {
  active?: boolean;
  workspace?: WorkspaceConfig | null;
  loadError?: string | null;
  widthError?: string | null;
  concealed?: boolean;
  onPreviewWidthChange?: (width: "standard" | "wide" | "full") => void;
  onRetry?: () => void;
  onSave?: () => Promise<void>;
}) {
  return (
    <SettingsSession
      active={active}
      workspace={snapshot}
      loadError={loadError}
      onRetry={onRetry}
      onSave={onSave}
    >
      <SettingsCategoryList />
      <SettingsDetail
        previewWidth="wide"
        onPreviewWidthChange={onPreviewWidthChange}
        widthError={widthError}
        concealed={concealed}
      />
    </SettingsSession>
  );
}

describe("SettingsSession", () => {
  it("shows preview width first and keeps a workspace draft across categories", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    const preview = view.getByRole("button", { name: "预览" });
    const workspaceButton = view.getByRole("button", { name: "工作区" });
    expect(preview.compareDocumentPosition(workspaceButton) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(preview).toHaveAttribute("aria-current", "true");
    expect(preview.className).toContain("mino-selected");
    expect(workspaceButton).not.toHaveAttribute("aria-current");
    expect(workspaceButton).not.toHaveAttribute("aria-pressed");
    expect(view.getByRole("radio", { name: "较宽" })).toBeChecked();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();

    await user.click(workspaceButton);
    const name = view.getByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("demo");
    expect(view.queryByRole("radio", { name: "较宽" })).toBeNull();
    await user.type(name, "x");
    await user.click(preview);
    await user.click(preview);
    await user.click(workspaceButton);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demox");
  });

  it("shows a retry and no text fields when config has not loaded", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    const view = render(
      <SessionTree workspace={null} loadError="无法读取配置" onRetry={onRetry} />,
    );
    expect(view.getByRole("radio", { name: "较宽" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("alert")).toHaveTextContent("无法读取配置");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("updates width immediately and saves only workspace fields", async () => {
    const user = userEvent.setup();
    const onPreviewWidthChange = vi.fn();
    const onSave = vi.fn().mockResolvedValue(undefined);
    const view = render(
      <SessionTree onPreviewWidthChange={onPreviewWidthChange} onSave={onSave} />,
    );
    await user.click(view.getByRole("radio", { name: "全宽" }));
    expect(onPreviewWidthChange).toHaveBeenCalledWith("full");

    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.clear(view.getByRole("textbox", { name: "名称" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "renamed");
    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "08");
    await user.clear(view.getByRole("textbox", { name: "忽略规则" }));
    await user.type(view.getByRole("textbox", { name: "忽略规则" }), "a/**{Enter}{Enter}  b/**  ");
    await user.click(view.getByRole("button", { name: "保存" }));

    expect(onSave).toHaveBeenCalledWith({
      name: "renamed",
      port: 8,
      host: "127.0.0.1",
      ignore: ["a/**", "b/**"],
    });
    expect(view.getByRole("status")).toHaveTextContent("已保存。重启 mino 后生效。");
  });

  it("keeps an invalid port local and restores the idle sentence after an edit", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn().mockRejectedValue(new Error("监听地址不能为空"));
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));

    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "1.5");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSave).not.toHaveBeenCalled();
    expect(view.getByRole("status")).toHaveTextContent("端口须为 0 到 65535 的整数");
    expect(view.getByRole("textbox", { name: "端口" })).toHaveValue("1.5");

    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "9");
    await user.clear(view.getByRole("textbox", { name: "监听地址" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSave).toHaveBeenCalledWith({
      name: "demo",
      port: 9,
      host: "",
      ignore: ["tmp/**"],
    });
    expect(view.getByRole("status")).toHaveTextContent("监听地址不能为空");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");

    await user.type(view.getByRole("textbox", { name: "名称" }), "x");
    expect(view.getByRole("status")).toHaveTextContent(
      "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
    );
  });

  it("disables workspace fields while a save is in flight", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => {};
    const onSave = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "较宽" })).toBeEnabled();
    await user.click(view.getByRole("button", { name: "工作区" }));
    for (const name of ["名称", "端口", "监听地址", "忽略规则"]) {
      expect(view.getByRole("textbox", { name })).toBeDisabled();
    }
    finish();
    await waitFor(() => expect(view.getByRole("textbox", { name: "名称" })).toBeEnabled());
  });

  it("keeps typed text when a newer snapshot arrives", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.type(name, "x");
    view.rerender(<SessionTree workspace={{ ...workspace, name: "saved" }} />);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demox");
  });

  it("copies an untouched form from a newer snapshot", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    view.rerender(<SessionTree workspace={{ ...workspace, name: "saved" }} />);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("saved");
  });

  it("shows the host warning on 工作区 and the width error on 预览", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree widthError="预览宽度未能写入配置" />);
    expect(within(view.container).getByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("非本机地址会把工作台暴露到网络上。")).toBeTruthy();
    expect(view.queryByRole("alert")).toBeNull();
  });

  it("drops the draft when the session goes inactive", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "x");
    view.rerender(<SessionTree active={false} />);
    view.rerender(<SessionTree active />);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");
    expect(view.getByRole("status")).toHaveTextContent(
      "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
    );
  });

  it("ignores a save that fails after the session goes inactive", async () => {
    const user = userEvent.setup();
    let finish: (error: Error) => void = () => {};
    const onSave = vi.fn(
      () =>
        new Promise<void>((_resolve, reject) => {
          finish = reject;
        }),
    );
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    view.rerender(<SessionTree active={false} onSave={onSave} />);
    finish(new Error("无法写入配置"));
    view.rerender(<SessionTree active onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");
    expect(view.getByRole("status")).not.toHaveTextContent("无法写入配置");
  });

  it("hides the detail stack when concealed", () => {
    const view = render(<SessionTree concealed />);
    expect(view.queryByRole("radio", { name: "较宽" })).toBeNull();
    expect(view.container.querySelector("[hidden]")).toBeTruthy();
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/features/settings/SettingsSession.test.tsx`

Expected: FAIL because `./SettingsSession` cannot be resolved.

- [ ] **Step 3: Write the session, list, and detail**

Create `web/src/features/settings/SettingsSession.tsx`:

```tsx
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import type { WorkspaceConfig } from "../../lib/api";

const IDLE =
  "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。";
const SAVED = "已保存。重启 mino 后生效。";
const PORT_ERROR = "端口须为 0 到 65535 的整数";

export type SettingsCategory = "preview" | "workspace";

export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
};

type SettingsSessionValue = {
  category: SettingsCategory;
  setCategory: (category: SettingsCategory) => void;
  name: string;
  port: string;
  host: string;
  ignoreText: string;
  editName: (value: string) => void;
  editPort: (value: string) => void;
  editHost: (value: string) => void;
  editIgnore: (value: string) => void;
  saving: boolean;
  status: string;
  save: () => Promise<void>;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
};

const SettingsSessionContext = createContext<SettingsSessionValue | null>(null);

export function useSettingsSession() {
  const value = useContext(SettingsSessionContext);
  if (!value) throw new Error("SettingsSession missing");
  return value;
}

export type SettingsSessionProps = {
  active: boolean;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
  onSave: (body: WorkspaceSave) => Promise<void>;
  children: ReactNode;
};

export function SettingsSession({
  active,
  workspace,
  loadError,
  onRetry,
  onSave,
  children,
}: SettingsSessionProps) {
  const [category, setCategory] = useState<SettingsCategory>("preview");
  const [name, setName] = useState("");
  const [port, setPort] = useState("");
  const [host, setHost] = useState("");
  const [ignoreText, setIgnoreText] = useState("");
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState(IDLE);
  const editedSinceSnapshot = useRef(false);
  const activeRef = useRef(active);
  const generation = useRef(0);

  useEffect(() => {
    const wasActive = activeRef.current;
    activeRef.current = active;
    if (!wasActive || active) return;
    generation.current += 1;
    editedSinceSnapshot.current = false;
    setCategory("preview");
    setName("");
    setPort("");
    setHost("");
    setIgnoreText("");
    setSaving(false);
    setStatus(IDLE);
  }, [active]);

  useEffect(() => {
    if (!active || !workspace || editedSinceSnapshot.current) return;
    setName(workspace.name);
    setPort(String(workspace.port));
    setHost(workspace.host);
    setIgnoreText(workspace.ignore.join("\n"));
  }, [active, workspace]);

  function edit(update: () => void) {
    editedSinceSnapshot.current = true;
    update();
    setStatus(IDLE);
  }

  async function save() {
    const portText = port.trim();
    if (!/^\d+$/.test(portText) || Number(portText) > 65535) {
      setStatus(PORT_ERROR);
      return;
    }
    const ignore = ignoreText
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line !== "");
    const generationAtStart = generation.current;
    setSaving(true);
    editedSinceSnapshot.current = false;
    setStatus(IDLE);
    try {
      await onSave({
        name: name.trim(),
        port: Number(portText),
        host: host.trim(),
        ignore,
      });
      if (generation.current !== generationAtStart) return;
      setStatus(SAVED);
    } catch (error) {
      if (generation.current !== generationAtStart) return;
      editedSinceSnapshot.current = true;
      setStatus(error instanceof Error ? error.message : "无法写入配置");
    } finally {
      if (generation.current === generationAtStart) setSaving(false);
    }
  }

  const value: SettingsSessionValue = {
    category,
    setCategory,
    name,
    port,
    host,
    ignoreText,
    editName: (next) => edit(() => setName(next)),
    editPort: (next) => edit(() => setPort(next)),
    editHost: (next) => edit(() => setHost(next)),
    editIgnore: (next) => edit(() => setIgnoreText(next)),
    saving,
    status,
    save,
    workspace,
    loadError,
    onRetry,
  };

  return <SettingsSessionContext.Provider value={value}>{children}</SettingsSessionContext.Provider>;
}
```

Create `web/src/features/settings/SettingsCategoryList.tsx`:

```tsx
import { useSettingsSession, type SettingsCategory } from "./SettingsSession";

const CATEGORIES: { id: SettingsCategory; label: string }[] = [
  { id: "preview", label: "预览" },
  { id: "workspace", label: "工作区" },
];

export function SettingsCategoryList() {
  const { category, setCategory } = useSettingsSession();
  return (
    <div className="flex flex-col">
      {CATEGORIES.map((item) => {
        const selected = category === item.id;
        return (
          <button
            key={item.id}
            type="button"
            className={`mino-list-row flex h-row w-full items-center px-2 text-left text-body text-fg ${
              selected ? "mino-selected" : ""
            }`}
            aria-current={selected ? "true" : undefined}
            onClick={() => setCategory(item.id)}
          >
            {item.label}
          </button>
        );
      })}
    </div>
  );
}
```

Create `web/src/features/settings/SettingsDetail.tsx`:

```tsx
import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";
import { useSettingsSession } from "./SettingsSession";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];

export type SettingsDetailProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  concealed: boolean;
};

export function SettingsDetail({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  concealed,
}: SettingsDetailProps) {
  const session = useSettingsSession();
  const title = session.category === "preview" ? "预览" : "工作区";

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-canvas" hidden={concealed} inert={concealed}>
      <div className="flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg">
        <span>{title}</span>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {session.category === "preview" ? (
          <fieldset className="flex flex-col gap-1 px-3 py-2 text-ui text-fg">
            <legend className="text-caption text-muted">预览宽度</legend>
            {WIDTHS.map((mode) => (
              <label key={mode} className="flex items-center gap-2">
                <input
                  type="radio"
                  name="preview-width"
                  value={mode}
                  checked={previewWidth === mode}
                  onChange={() => onPreviewWidthChange(mode)}
                />
                {WIDTH_LABELS[mode]}
              </label>
            ))}
            {widthError ? <p role="alert">{widthError}</p> : null}
          </fieldset>
        ) : !session.workspace ? (
          session.loadError ? (
            <div className="px-3 py-2 text-ui text-fg">
              <p role="alert">{session.loadError}</p>
              <button
                type="button"
                className="mino-chrome-button mt-2 h-control rounded-control border border-line px-2"
                onClick={session.onRetry}
              >
                重试
              </button>
            </div>
          ) : null
        ) : (
          <form
            className="flex flex-col gap-3 px-3 py-2 text-ui text-fg"
            onSubmit={(event) => {
              event.preventDefault();
              void session.save();
            }}
          >
            <label className="flex flex-col gap-1">
              名称
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.name}
                disabled={session.saving}
                onChange={(event) => session.editName(event.target.value)}
              />
            </label>
            <label className="flex flex-col gap-1">
              端口
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.port}
                inputMode="numeric"
                disabled={session.saving}
                onChange={(event) => session.editPort(event.target.value)}
              />
            </label>
            <div className="flex flex-col gap-1">
              <label className="flex flex-col gap-1">
                监听地址
                <input
                  className="h-control rounded-control border border-line bg-canvas px-2"
                  value={session.host}
                  disabled={session.saving}
                  onChange={(event) => session.editHost(event.target.value)}
                />
              </label>
              <span className="text-caption text-muted">非本机地址会把工作台暴露到网络上。</span>
            </div>
            <label className="flex flex-col gap-1">
              忽略规则
              <textarea
                rows={4}
                className="rounded-control border border-line bg-canvas px-2 py-1"
                value={session.ignoreText}
                disabled={session.saving}
                onChange={(event) => session.editIgnore(event.target.value)}
              />
            </label>
            <div className="flex flex-col gap-1">
              <button
                type="submit"
                className="mino-chrome-button h-control rounded-control border border-line px-2"
                disabled={session.saving}
              >
                保存
              </button>
              <p role="status" className="text-caption text-muted">
                {session.status}
              </p>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}
```

The provider must stay a context provider only. Do not wrap `children` in a DOM element.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/features/settings/SettingsSession.test.tsx src/features/settings/SettingsPane.test.tsx`

Expected: PASS. `SettingsPane` tests still pass because this task does not change that file.

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsSession.tsx web/src/features/settings/SettingsCategoryList.tsx web/src/features/settings/SettingsDetail.tsx web/src/features/settings/SettingsSession.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): add a settings session split by category

The draft and the selected category need a home that survives switching between preview width and workspace fields.

EOF
)"
```

---

### Task 2: Show the selected category in the main column

**Files:**
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx`
- Modify: `README.md`
- Delete: `web/src/features/settings/SettingsPane.tsx`
- Delete: `web/src/features/settings/SettingsPane.test.tsx`
- Test: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: `SettingsSession`, `SettingsCategoryList`, `SettingsDetail`, and `WorkspaceSave` from Task 1. Existing `loadConfig`, `saveWorkspace`, `changePreviewWidth`, `collapseSidebar`, `sidebarView`, and `sidebarCollapsed`.
- Produces: while `sidebarView === "settings"` and the sidebar is expanded, the sidebar body is `SettingsCategoryList` and the main column shows `SettingsDetail` with `concealed={false}`. The file stack has `hidden` and `inert`. While that view is collapsed, `SettingsDetail` gets `concealed` and the file stack is visible. `SettingsSession` stays wrapped around `<main>` with `active={sidebarView === "settings"}`.

Leave these tests unchanged:

- `patches preview width from the status bar`
- `keeps a newer width when the config read arrives late`
- `ignores an older failed width write`

- [ ] **Step 1: Rewrite the shell tests that assume the form is in the sidebar**

In `web/src/app/WorkbenchApp.settings.test.tsx`, replace `opens settings from the activity bar and drops the draft on Explorer` with:

```tsx
  it("opens settings from the activity bar and drops the draft on Explorer", async () => {
    const user = userEvent.setup();
    const calls = stubApis();
    const view = render(<WorkbenchApp />);
    const activity = view.getByRole("navigation", { name: "Activity" });
    const activityButtons = within(activity).getAllByRole("button");
    expect(activityButtons).toHaveLength(2);
    expect(activityButtons[0]).toHaveAccessibleName("Explorer");
    expect(activityButtons[1]).toHaveAccessibleName("设置");
    expect(
      activityButtons[0].compareDocumentPosition(activityButtons[1]) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    const explorer = view.getByRole("button", { name: "Explorer" });
    const settings = view.getByRole("button", { name: "设置" });
    expect(explorer).toHaveAttribute("aria-controls", "sidebar");
    expect(settings).toHaveAttribute("aria-controls", "sidebar");
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(settings).not.toHaveAttribute("aria-pressed");
    const explorerAside = view.getByRole("complementary", { name: "Explorer" });
    expect(explorerAside).toHaveAttribute("id", "sidebar");
    expect(within(explorerAside).queryByRole("button", { name: "设置" })).toBeNull();

    await user.click(await view.findByRole("button", { name: "docs" }));
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();

    await user.click(settings);
    const aside = view.getByRole("complementary", { name: "设置" });
    expect(aside.firstElementChild).toHaveTextContent("设置");
    expect(within(aside).queryByRole("button", { name: "Expand all" })).toBeNull();
    expect(within(aside).queryByRole("button", { name: "Collapse all" })).toBeNull();
    expect(within(aside).getByRole("button", { name: "Collapse settings" })).toBeTruthy();
    const previewCategory = within(aside).getByRole("button", { name: "预览" });
    const workspaceCategory = within(aside).getByRole("button", { name: "工作区" });
    expect(
      previewCategory.compareDocumentPosition(workspaceCategory) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(previewCategory).toHaveAttribute("aria-current", "true");
    expect(previewCategory.className).toContain("mino-selected");
    expect(view.getByText("预览", { selector: "span" })).toBeTruthy();
    expect(await view.findByRole("radio", { name: "全宽" })).toBeChecked();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByText("docs / sample.md")).toBeNull();
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(explorer).toHaveAttribute("aria-expanded", "false");

    await user.click(view.getByRole("radio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls)).toEqual([JSON.stringify({ previewWidth: "standard" })]);
    });

    await user.click(workspaceCategory);
    const name = view.getByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("notes");
    expect(view.queryByRole("radio", { name: "标宽" })).toBeNull();
    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("renamed");

    await user.click(explorer);
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Expand all" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Collapse explorer" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    await user.click(view.getByRole("button", { name: "Collapse explorer" }));
    expect(explorer).toHaveFocus();
    expect(explorer).toHaveAttribute("aria-expanded", "false");
    await user.click(settings);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });
```

Replace `closes quick open without leaving settings` with:

```tsx
  it("closes quick open without leaving settings", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "demo" }));
    expect(view.getByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });
```

Replace `closes only the width menu on the first Escape` with:

```tsx
  it("closes only the width menu on the first Escape", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "unsaved");

    await user.click(view.getByRole("button", { name: "demo" }));
    await user.type(view.getByRole("combobox"), "sample");
    await user.click(await view.findByRole("option"));
    expect(view.queryByRole("dialog")).toBeNull();

    const width = await view.findByRole("button", { name: "全宽" });
    await user.click(width);
    expect(width).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("unsaved");
    expect(settings).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("unsaved");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(settings).toHaveAttribute("aria-expanded", "true");
  });
```

Replace `keeps the draft while the sidebar is collapsed` with:

```tsx
  it("keeps the draft and the preview iframe while the sidebar is collapsed", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(await view.findByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    const iframe = await waitFor(() => {
      const node = view.container.querySelector("iframe");
      expect(node).toBeTruthy();
      return node;
    });
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "z");
    expect(view.queryByText("docs / sample.md")).toBeNull();
    await user.click(view.getByRole("button", { name: "Collapse settings" }));
    expect(settings).toHaveFocus();
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "预览" })).toBeNull();
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
    expect(view.getByText("docs / sample.md")).toBeTruthy();
    expect(view.container.querySelector("iframe")).toBe(iframe);
    await user.click(settings);
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(view.container.querySelector("iframe")).toBe(iframe);
  });
```

In `opens the clicked view from a collapsed sidebar`, replace the last expectation:

```tsx
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
```

with:

```tsx
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("radio", { name: "全宽" })).toBeChecked();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
```

In `drops the draft when Explorer opens a collapsed settings view`, after `await user.click(settings)`, open 工作区 before typing. The body becomes:

```tsx
  it("drops the draft when Explorer opens a collapsed settings view", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(settings);
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(settings);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });
```

Replace `does not reread config when a collapsed settings view expands` with:

```tsx
  it("does not reread config when a collapsed settings view expands", async () => {
    const user = userEvent.setup();
    let reads = 0;
    stubApis({
      configGet() {
        reads += 1;
        return json({ error: "无法读取配置" }, 500);
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(await view.findByRole("button", { name: "工作区" }));
    expect(await view.findByRole("button", { name: "重试" })).toBeTruthy();
    expect(reads).toBe(2);
    await user.click(settings);
    await user.click(settings);
    expect(view.getByRole("button", { name: "重试" })).toBeTruthy();
    expect(reads).toBe(2);
  });
```

Replace `applies an in-flight workspace save after returning to settings` with:

```tsx
  it("applies an in-flight workspace save after returning to settings", async () => {
    const user = userEvent.setup();
    let resolveSave: (response: Response) => void = () => {};
    stubApis({
      configPatch(body) {
        const sent = JSON.parse(body) as Record<string, unknown>;
        if ("previewWidth" in sent) return json({ ...config, previewWidth: sent.previewWidth });
        return new Promise((resolve) => {
          resolveSave = resolve;
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    expect(again).toHaveValue("notes");
    await user.type(again, "x");
    resolveSave(json({ ...config, name: "later" }));
    await waitFor(() => expect(again).toHaveValue("notesx"));
  });
```

Replace `applies an in-flight workspace save when the form was not edited again` with:

```tsx
  it("applies an in-flight workspace save when the form was not edited again", async () => {
    const user = userEvent.setup();
    let resolveSave: (response: Response) => void = () => {};
    stubApis({
      configPatch(body) {
        const sent = JSON.parse(body) as Record<string, unknown>;
        if ("previewWidth" in sent) return json({ ...config, previewWidth: sent.previewWidth });
        return new Promise((resolve) => {
          resolveSave = resolve;
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    expect(again).toHaveValue("notes");
    resolveSave(json({ ...config, name: "later" }));
    await waitFor(() => expect(again).toHaveValue("later"));
  });
```

Replace `does not start another config read while the first one is still running` with:

```tsx
  it("does not start another config read while the first one is still running", async () => {
    const user = userEvent.setup();
    let reads = 0;
    let resolveGet: (response: Response) => void = () => {};
    stubApis({
      configGet() {
        reads += 1;
        return new Promise((resolve) => {
          resolveGet = resolve;
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(reads).toBe(1);
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "重试" })).toBeNull();
    resolveGet(json(config));
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(reads).toBe(1);
  });
```

Replace `retries a failed config read when settings open` with:

```tsx
  it("retries a failed config read when settings open", async () => {
    const user = userEvent.setup();
    let reads = 0;
    stubApis({
      configGet() {
        reads += 1;
        if (reads < 3) return json({ error: "无法读取配置" }, 500);
        return json(config);
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(view.getByRole("radio", { name: "较宽" })).toBeTruthy();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(await view.findByRole("button", { name: "重试" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(reads).toBe(2);
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });
```

Startup width before config loads is `wide`, so the radio on 预览 is 较宽. The failed startup read does not change that.

Replace `shows the form when opening settings retries a failed read` with:

```tsx
  it("shows the form when opening settings retries a failed read", async () => {
    const user = userEvent.setup();
    let reads = 0;
    stubApis({
      configGet() {
        reads += 1;
        if (reads === 1) return json({ error: "无法读取配置" }, 500);
        return json(config);
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(await view.findByRole("radio", { name: "全宽" })).toBeChecked();
    expect(view.queryByRole("button", { name: "重试" })).toBeNull();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.queryByRole("button", { name: "重试" })).toBeNull();
  });
```

Replace `keeps a newer width when a workspace save returns the file width` with:

```tsx
  it("keeps a newer width when a workspace save returns the file width", async () => {
    const user = userEvent.setup();
    stubApis({
      configPatch(body) {
        const sent = JSON.parse(body) as Record<string, unknown>;
        if ("previewWidth" in sent) return json({ error: "无法写入配置" }, 500);
        return json({ ...config, ...sent, previewWidth: "full" });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(await view.findByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await view.findByRole("radio", { name: "全宽" });
    await user.click(view.getByRole("radio", { name: "标宽" }));
    expect(await view.findByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
    expect(view.getByRole("button", { name: "标宽" })).toHaveAttribute("title", "预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.queryByRole("alert")).toBeNull();
    expect(view.getByRole("button", { name: "标宽" })).toHaveAttribute("title", "预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(await view.findByRole("status")).toHaveTextContent("已保存。重启 mino 后生效。");
    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    expect(view.getByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
  });
```

Replace `closes quick open and leaves the width menu open` with:

```tsx
  it("closes quick open and leaves the width menu open", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    await view.findByRole("textbox", { name: "名称" });
    await user.click(view.getByRole("button", { name: "demo" }));
    await user.type(view.getByRole("combobox"), "sample");
    await user.click(await view.findByRole("option"));
    const width = await view.findByRole("button", { name: "全宽" });
    await user.click(width);
    expect(width).toHaveAttribute("aria-expanded", "true");
    await user.keyboard("{Control>}p{/Control}");
    expect(view.getByRole("dialog")).toBeTruthy();
    expect(width).toHaveAttribute("aria-expanded", "true");
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(width).toHaveAttribute("aria-expanded", "true");
    expect(view.getByRole("textbox", { name: "名称" })).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("button", { name: "设置" })).toHaveAttribute("aria-expanded", "true");
  });
```

- [ ] **Step 2: Run the shell tests to verify they fail**

Run: `cd web && npm test -- src/app/WorkbenchApp.settings.test.tsx`

Expected: FAIL because opening settings still mounts the old sidebar form, so 名称 is present and the category buttons are absent.

- [ ] **Step 3: Wire the session into the workbench**

In `web/src/app/WorkbenchApp.tsx`, replace the settings import:

```tsx
import { SettingsCategoryList } from "../features/settings/SettingsCategoryList";
import { SettingsDetail } from "../features/settings/SettingsDetail";
import { SettingsSession, type WorkspaceSave } from "../features/settings/SettingsSession";
```

Remove the `SettingsPane` import.

Above `return`, next to `gridCols`, add:

```tsx
  const settingsExpanded = sidebarView === "settings" && !sidebarCollapsed;
```

Wrap the existing `<main>` in `SettingsSession`. The provider adds no DOM node, so `<main>` stays a flex child of the page column. Put the session outside `<main>` and inside the page root, with the header and status bar as siblings:

```tsx
      <SettingsSession
        active={sidebarView === "settings"}
        workspace={workspace}
        loadError={configError}
        onRetry={() => void loadConfig()}
        onSave={saveWorkspace}
      >
        <main className={`grid min-h-0 flex-1 ${gridCols}`}>
          {/* Keep the activity <nav> unchanged. The aside body and the section children change below. */}
        </main>
      </SettingsSession>
```

In the sidebar body, replace the `SettingsPane` branch with:

```tsx
            {sidebarView === "settings" ? (
              <SettingsCategoryList />
            ) : (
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
            )}
```

Replace the main `<section>` children so the path header and `PreviewPane` sit in one stack, and the detail is a sibling:

```tsx
        <section className="flex min-w-0 flex-col bg-canvas">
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
            />
          ) : null}
        </section>
```

Do not change `showView`, `collapseSidebar`, `loadConfig`, `changePreviewWidth`, or `saveWorkspace`.

Delete `web/src/features/settings/SettingsPane.tsx` and `web/src/features/settings/SettingsPane.test.tsx`.

In `README.md`, replace the Settings bullet with:

```markdown
- **Settings** (设置) is the bottom activity-bar icon. It shares the sidebar slot with Explorer, and only one of those views is visible at a time. The settings sidebar lists 预览 and 工作区. The main column shows the selected category: preview width, or the workspace fields. Opening settings selects 预览. The icon of the visible view collapses the sidebar; that same icon expands it and returns to the same category. The other icon switches views, and from a collapsed sidebar it also opens the column. Collapse keeps the category and unsaved workspace fields, and shows the file preview again. Switching to Explorer drops the draft. Escape does not close settings. Preview width applies immediately. Name, port, host, and extra ignore patterns are saved into `.mino/config.toml` and apply the next time mino starts. The port field shows the file value; `--port` still wins for the current process.
```

In the status-bar paragraph, change the last clause from `The settings form edits the same value.` to `The 预览 category edits the same value.`

Replace manual smoke step 7 with:

```markdown
7. Open 设置 from the activity bar. On 预览, switch the open Markdown file to 全宽, refresh, and confirm the width remains. Open 工作区, save a different workspace name, and confirm the command center keeps the current name until mino is restarted.
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npm test -- src/app/WorkbenchApp.settings.test.tsx src/features/settings/SettingsSession.test.tsx`

Expected: PASS.

Then run: `cd web && npm test`

Expected: PASS. No remaining import of `SettingsPane`.

- [ ] **Step 5: Commit**

```bash
git add web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.settings.test.tsx web/src/features/settings/SettingsPane.tsx web/src/features/settings/SettingsPane.test.tsx README.md
git commit -m "$(cat <<'EOF'
feat(web): show the selected settings category in the main column

The sidebar is only wide enough for the category list, and collapsing settings should bring the same preview back.

EOF
)"
```

`git add` of the deleted pane files records the deletions. Do not add unrelated dirty paths.
