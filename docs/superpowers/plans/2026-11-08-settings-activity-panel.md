# Settings Activity Panel Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Open settings from a gear at the bottom of the activity bar, sharing one sidebar column with Explorer.

**Architecture:** `WorkbenchApp` stores `sidebarView` (`explorer` or `settings`) and the existing `sidebarCollapsed` flag. One sidebar column swaps its header and body. The settings form stays mounted while that view is collapsed, and unmounts when the view becomes Explorer. Preview width, config fetch, and `SettingsPane` stay as they are.

**Tech Stack:** React 19, TypeScript, Vitest, Testing Library, Tailwind 4.

**Spec:** `docs/superpowers/specs/2026-11-08-settings-activity-panel-design.md` (approved 2026-11-08).

## Global Constraints

- `sidebarView` is `explorer` or `settings`. Initial state is Explorer, expanded. Remove `settingsOpen`.
- The settings form mounts only while `sidebarView` is `settings`, including while the column is collapsed. Switching to Explorer unmounts it.
- Collapse never changes `sidebarView`.
- Entering the settings view calls `loadConfig` only when `workspace` is still null. Expanding a collapsed settings view does not.
- Preview width stays workbench state and is not part of the draft. Collapse and switching views do not revert it.
- A workspace save already in flight is not cancelled. On success, replace the snapshot. The form effect copies that snapshot back into the fields.
- Escape does not change the view, the collapsed flag, or the draft. Quick Open and the status-bar width menu still close on Escape first.
- Activity buttons use `aria-expanded`, not `aria-pressed`. Names are `Explorer` and `设置`.
- Header collapse names are `Collapse explorer` and `Collapse settings`.
- The gear is one filled 16×16 path, `currentColor`, no hex and no new color token.
- Do not edit `SettingsPane.tsx`, the config API, the server, or the config file.
- The worktree has unrelated uncommitted edits. Each commit adds only the paths listed in that step.
- No raw hex or `rgb(` / `hsl(` in `web/src` components. Do not set `data-theme`.

## File structure

- `web/src/components/Icon.tsx` — add the `settings` gear. `IconName` is `keyof typeof ICON_PATHS`, so no separate type edit.
- `web/src/components/Icon.test.ts` — the gear is present and has no hex color.
- `web/src/app/WorkbenchApp.tsx` — activity-bar button, `sidebarView`, header swap, remove the footer button and the Escape listener that closes settings.
- `web/src/app/WorkbenchApp.settings.test.tsx` — the behaviors in the spec's Testing section.
- `README.md` — the settings bullet and manual smoke step 7.

`web/src/app/WorkbenchApp.classes.test.ts` already requires `border-accent`, `text-strong`, `w-activity`, and `size={20}` in `WorkbenchApp.tsx`. Keep those strings.

---

### Task 1: Settings gear

**Files:**
- Modify: `web/src/components/Icon.tsx`
- Test: `web/src/components/Icon.test.ts`

**Interfaces:**
- Consumes: `ICON_PATHS` and `Icon({ name, size })`. Missing names render `null`. Fills not listed in `ICON_FILLS` use `currentColor`.
- Produces: `IconName` includes `"settings"`. The path is a hub with teeth. Later tasks render `<Icon name="settings" size={20} />`.

- [ ] **Step 1: Write the failing test**

Append to the `describe` in `web/src/components/Icon.test.ts`:

```ts
  it("draws a currentColor settings gear", () => {
    const entry = source.slice(source.indexOf("settings:"));
    expect(entry.startsWith('settings: "')).toBe(true);
    expect(entry.slice(0, entry.indexOf("\n"))).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
  });
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/components/Icon.test.ts`

Expected: FAIL because `settings:` is absent and `entry.startsWith` is false.

- [ ] **Step 3: Add the icon**

In `web/src/components/Icon.tsx`, add this entry to `ICON_PATHS` after `explorer`. Do not add it to `ICON_FILLS`.

```ts
  settings:
    "M6.7 1.5h2.6l.4 1.55a4.7 4.7 0 0 1 1.15.45l1.4-.85 1.85 1.85-.85 1.4a4.7 4.7 0 0 1 .45 1.15l1.55.4v2.6l-1.55.4a4.7 4.7 0 0 1-.45 1.15l.85 1.4-1.85 1.85-1.4-.85a4.7 4.7 0 0 1-1.15.45l-.4 1.55H6.7l-.4-1.55a4.7 4.7 0 0 1-1.15-.45l-1.4.85-1.85-1.85.85-1.4a4.7 4.7 0 0 1-.45-1.15L1.5 9.3V6.7l1.55-.4a4.7 4.7 0 0 1 .45-1.15l-.85-1.4 1.85-1.85 1.4.85a4.7 4.7 0 0 1 1.15-.45zM8 6.15a1.85 1.85 0 1 0 0 3.7 1.85 1.85 0 0 0 0-3.7z",
```

`Icon` already uses `fillRule="evenodd"`, so the inner subpath is the hole.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/components/Icon.test.ts`

Expected: PASS, including the existing "reads file-type color from tokens" test.

- [ ] **Step 5: Commit**

```bash
git add web/src/components/Icon.tsx web/src/components/Icon.test.ts
git commit -m "$(cat <<'EOF'
feat(web): add a settings gear icon

Settings needs an activity-bar glyph that matches the existing single-color icons.

EOF
)"
```

---

### Task 2: Activity-bar settings view

**Files:**
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx`
- Modify: `README.md`
- Test: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: `Icon` name `"settings"` from Task 1. Existing `loadConfig`, `saveWorkspace`, `changePreviewWidth`, `collapseSidebar`, `SettingsPane`, and `workspace` snapshot. `SettingsPane` resets name, port, host, and ignore in an effect whenever `workspace` changes.
- Produces: `showView(view: "explorer" | "settings")`. If that view is already visible, it collapses the sidebar. Otherwise it selects the view and expands the sidebar. It calls `loadConfig()` only when selecting settings from another view while `workspace === null`.

Leave these tests in `WorkbenchApp.settings.test.tsx` unchanged. They already open settings with `getByRole("button", { name: "设置" })` and assert width, save, retry, and late responses:

- `patches preview width from the status bar`
- `retries a failed config read when settings open`
- `shows the form when opening settings retries a failed read`
- `keeps a newer width when the config read arrives late`
- `keeps a newer width when a workspace save returns the file width`
- `ignores an older failed width write`

- [ ] **Step 1: Rewrite the shell tests**

Replace the test named `swaps the tree and patches preview width` with:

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
    expect(activityButtons[1].className).toContain("mt-auto");

    const explorer = view.getByRole("button", { name: "Explorer" });
    const settings = view.getByRole("button", { name: "设置" });
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(settings).not.toHaveAttribute("aria-pressed");
    const explorerAside = view.getByRole("complementary", { name: "Explorer" });
    expect(within(explorerAside).queryByRole("button", { name: "设置" })).toBeNull();

    await user.click(await view.findByRole("button", { name: "docs" }));
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();

    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("notes");
    const aside = view.getByRole("complementary", { name: "设置" });
    expect(aside.firstElementChild).toHaveTextContent("设置");
    expect(within(aside).queryByRole("button", { name: "Expand all" })).toBeNull();
    expect(within(aside).queryByRole("button", { name: "Collapse all" })).toBeNull();
    expect(within(aside).getByRole("button", { name: "Collapse settings" })).toBeTruthy();
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(explorer).toHaveAttribute("aria-expanded", "false");

    await user.click(view.getByRole("radio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls)).toEqual([JSON.stringify({ previewWidth: "standard" })]);
    });

    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(explorer);
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Expand all" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Collapse explorer" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    await user.click(settings);
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
  });
```

Replace `closes quick open before leaving settings` with:

```tsx
  it("closes quick open without leaving settings", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "demo" }));
    expect(view.getByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });
```

Replace the tail of `closes only the width menu on the first Escape`, from `expect(settings).toHaveAttribute("aria-pressed", "true");` through the end of that test, with:

```tsx
    expect(settings).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("unsaved");
    expect(settings).toHaveAttribute("aria-expanded", "true");
  });
```

Replace `keeps the draft while the sidebar is collapsed` with:

```tsx
  it("keeps the draft while the sidebar is collapsed", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "Collapse settings" }));
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
    await user.click(settings);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(view.getByRole("button", { name: "Collapse settings" })).toBeTruthy();
  });
```

After that test, add:

```tsx
  it("opens the clicked view from a collapsed sidebar", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "docs" });
    const explorer = view.getByRole("button", { name: "Explorer" });
    const settings = view.getByRole("button", { name: "设置" });

    await user.click(explorer);
    expect(explorer).toHaveAttribute("aria-expanded", "false");
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();

    await user.click(explorer);
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();

    await user.click(explorer);
    await user.click(settings);
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(explorer).toHaveAttribute("aria-expanded", "false");
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });

  it("drops the draft when Explorer opens a collapsed settings view", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(settings);
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(settings);
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });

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
    expect(await view.findByRole("button", { name: "重试" })).toBeTruthy();
    expect(reads).toBe(2);
    await user.click(settings);
    await user.click(settings);
    expect(view.getByRole("button", { name: "重试" })).toBeTruthy();
    expect(reads).toBe(2);
  });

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
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    expect(again).toHaveValue("notes");
    await user.type(again, "x");
    resolveSave(json({ ...config, name: "later" }));
    await waitFor(() => expect(again).toHaveValue("later"));
  });
```

In `closes quick open and leaves the width menu open`, after the last two assertions, add:

```tsx
    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.getByRole("button", { name: "设置" })).toHaveAttribute("aria-expanded", "true");
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd web && npm test -- src/app/WorkbenchApp.settings.test.tsx`

Expected: FAIL in `opens settings from the activity bar and drops the draft on Explorer`. The activity navigation has one button, so `toHaveLength(2)` fails.

- [ ] **Step 3: Implement the shell**

In `web/src/app/WorkbenchApp.tsx`, add this helper next to `rememberRecent`:

```tsx
function activityButtonClass(selected: boolean) {
  return `mino-icon-button grid h-activity w-activity place-items-center border-l-2 ${
    selected ? "border-accent text-strong" : "border-transparent text-muted"
  }`;
}
```

Replace `const [settingsOpen, setSettingsOpen] = useState(false);` with:

```tsx
  const [sidebarView, setSidebarView] = useState<"explorer" | "settings">("explorer");
```

Delete the effect that calls `setSettingsOpen(false)` on Escape. Do not add another Escape listener.

Delete `toggleSidebar`. Keep `collapseSidebar`. After `collapseSidebar`, add:

```tsx
  const showView = useCallback(
    (view: "explorer" | "settings") => {
      if (sidebarView === view && !sidebarCollapsed) {
        setSidebarCollapsed(true);
        return;
      }
      if (view === "settings" && sidebarView !== "settings" && workspace === null) {
        void loadConfig();
      }
      setSidebarView(view);
      setSidebarCollapsed(false);
    },
    [loadConfig, sidebarCollapsed, sidebarView, workspace],
  );
```

Replace the activity `nav` and the whole `aside` (including the footer button) with:

```tsx
        <nav
          className="flex h-full w-activity flex-col border-r border-split bg-canvas"
          aria-label="Activity"
        >
          <button
            type="button"
            className={activityButtonClass(sidebarView === "explorer" && !sidebarCollapsed)}
            aria-label="Explorer"
            aria-expanded={sidebarView === "explorer" && !sidebarCollapsed}
            title="Explorer"
            onClick={() => showView("explorer")}
          >
            <Icon name="explorer" size={20} />
          </button>
          <button
            type="button"
            className={`mt-auto ${activityButtonClass(sidebarView === "settings" && !sidebarCollapsed)}`}
            aria-label="设置"
            aria-expanded={sidebarView === "settings" && !sidebarCollapsed}
            title="设置"
            onClick={() => showView("settings")}
          >
            <Icon name="settings" size={20} />
          </button>
        </nav>

        <aside
          className={`flex h-full min-h-0 flex-col overflow-hidden border-r border-split bg-subtle ${
            sidebarCollapsed ? "invisible w-0 border-r-0 p-0" : "min-w-0"
          }`}
          aria-label={sidebarView === "settings" ? "设置" : "Explorer"}
          aria-hidden={sidebarCollapsed}
          inert={sidebarCollapsed}
        >
          <div className="flex h-header shrink-0 items-center justify-between px-2 text-caption font-semibold uppercase tracking-[0.04em] text-muted">
            <span>{sidebarView === "settings" ? "设置" : "Explorer"}</span>
            <div className="flex items-center">
              {sidebarView === "explorer" ? (
                <>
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
                </>
              ) : null}
              <button
                type="button"
                className="mino-icon-button grid size-6 place-items-center rounded-icon text-fg"
                aria-label={sidebarView === "settings" ? "Collapse settings" : "Collapse explorer"}
                title={sidebarView === "settings" ? "Collapse settings" : "Collapse explorer"}
                onClick={collapseSidebar}
              >
                <Icon name="collapse" size={16} />
              </button>
            </div>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto">
            {sidebarView === "settings" ? (
              <SettingsPane
                previewWidth={previewWidth}
                onPreviewWidthChange={changePreviewWidth}
                widthError={widthError}
                workspace={workspace}
                loadError={configError}
                onRetry={() => void loadConfig()}
                onSave={saveWorkspace}
              />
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
          </div>
        </aside>
```

Do not change `gridCols`, `saveWorkspace`, or `changePreviewWidth`. Do not unmount the `aside` when it is collapsed.

- [ ] **Step 4: Run the settings tests to verify they pass**

Run: `cd web && npm test -- src/app/WorkbenchApp.settings.test.tsx src/app/WorkbenchApp.classes.test.ts`

Expected: PASS.

- [ ] **Step 5: Update the README**

Replace the settings bullet under `## Workbench` with:

```md
- **Settings** (设置) is the bottom activity-bar icon. It shares the sidebar slot with Explorer, and only one of those views is visible at a time. The icon of the visible view collapses the sidebar; that same icon expands it. The other icon switches views, and from a collapsed sidebar it also opens the column. Collapse keeps unsaved workspace fields. Switching to Explorer drops them. Escape does not close settings. Preview width applies immediately. Name, port, host, and extra ignore patterns are saved into `.mino/config.toml` and apply the next time mino starts. The port field shows the file value; `--port` still wins for the current process.
```

Replace manual smoke step 7 with:

```md
7. Open 设置 from the activity bar, switch the open Markdown file to 全宽, refresh, and confirm the width remains. Save a different workspace name and confirm the command center keeps the current name until mino is restarted.
```

Leave the sentence that says the status bar and the settings form edit the same preview width.

- [ ] **Step 6: Run the web tests**

Run: `cd web && npm test`

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.settings.test.tsx README.md
git commit -m "$(cat <<'EOF'
feat(web): open settings from the activity bar

Settings was a mode of the Explorer column. Give it the bottom activity icon so the two views share one sidebar slot.

EOF
)"
```
