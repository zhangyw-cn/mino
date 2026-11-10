# Settings as an Activity-Bar Panel

**Date:** 2026-11-08  
**Status:** Approved for planning  
**Scope:** Open settings from the bottom of the activity bar, in the same sidebar slot as Explorer, one view at a time  
**Approach:** One sidebar column. The shell stores the active view and whether that column is collapsed.

This replaces the sidebar chrome in [2026-11-07-mino-settings-panel-design.md](2026-11-07-mino-settings-panel-design.md). The form, `GET`/`PATCH /api/config`, `.mino/config.toml`, and preview-width persistence stay as that spec describes them.

## Problem

Settings is a button pinned to the bottom of the Explorer column. Activating it replaces the file tree in that column, and activating it again restores the tree. The activity bar has only Explorer. Settings is a mode of Explorer, not a peer of it.

## Goals

1. Put a settings icon at the bottom of the activity bar. Explorer stays at the top. Remove the sidebar footer button.
2. Show one sidebar view at a time. Explorer and settings share the existing sidebar column.
3. Clicking the activity icon of the visible view collapses the sidebar. Clicking it again expands that same view.
4. Clicking the other activity icon shows that view and leaves the sidebar open. If the sidebar is collapsed, that click also expands it.
5. Keep an unsaved workspace draft across collapse. Discard it when the view changes to Explorer.
6. Stop closing settings on Escape. Quick Open and the status-bar width menu still close on Escape first.

## Non-Goals

- Editing the settings form, its validation, or its save copy
- Changing `/api/config`, the config file, or when preview width is written
- A keyboard shortcut that opens settings
- Remembering the active view or the collapsed flag across a refresh
- A second sidebar column, a resizable sidebar, or settings outside the sidebar
- Closing Explorer with Escape
- Cancelling a workspace save that is already in flight

## Decisions

- The shell stores `sidebarView` (`explorer` or `settings`) and `sidebarCollapsed`. Initial state is Explorer, expanded. `settingsOpen` goes away.
- The settings form mounts only while `sidebarView` is `settings`, including while the column is collapsed. Switching to Explorer unmounts it.
- Collapse never changes `sidebarView`. The header collapse control and the active activity icon both only collapse.
- Entering the settings view loads config only when the in-memory workspace snapshot is still missing and no read is already in flight. Expanding a collapsed settings view does not load again.
- Preview width stays workbench state. It is not part of the draft.
- The gear is a new `settings` icon in the existing icon set: one filled 16×16 path depicting a hub with teeth, `currentColor`, no hex color, no new token. Its weight matches the Explorer icon.

## Activity bar

The activity bar remains the first grid column (`aria-label` `Activity`). It is a full-height column. Explorer is the first button. Settings is the last button, aligned to the bottom. Tab order is Explorer, then settings.

Each button:

| | Explorer | Settings |
|---|---|---|
| Accessible name and `title` | `Explorer` | `设置` |
| Icon | existing `explorer` | new `settings` gear |
| `aria-expanded` | true only when the sidebar is open and the view is Explorer | true only when the sidebar is open and the view is settings |

The expanded current view uses the accent left border and strong foreground. The other icon, and both icons while the sidebar is collapsed, use a transparent left border and muted foreground.

Clicks:

| Sidebar | Click | Result |
|---|---|---|
| Open on Explorer | Explorer | Collapse. View stays Explorer |
| Open on Explorer | 设置 | View becomes settings. Sidebar stays open |
| Open on settings | 设置 | Collapse. View stays settings |
| Open on settings | Explorer | View becomes Explorer. Sidebar stays open. The form unmounts |
| Collapsed | Explorer | View becomes Explorer, the sidebar opens, and a mounted form unmounts |
| Collapsed | 设置 | View becomes settings and the sidebar opens |

The header collapse control still only collapses. On Explorer its name and `title` stay `Collapse explorer`. On settings they are `Collapse settings`.

## Sidebar column

The grid stays three columns: activity bar, sidebar, preview. Width and the collapsed column (`0px`, `invisible`, no border, `aria-hidden`, `inert`) stay as they are. The collapsed column remains mounted.

The column's accessible name is `Explorer` or `设置`, matching the view.

**Explorer.** Header title `Explorer`. Actions: Expand all, Collapse all, divider, Collapse explorer. Body: the file tree.

**Settings.** Header title `设置`. The only action is Collapse settings. Body: the existing settings form. Expand all and Collapse all are absent.

There is no footer button.

Expanded directories, the selected file, and the preview survive a view change. The tree unmounts while settings is showing and mounts again from that saved expand state. Tree scroll position is not preserved.

## Draft and config

Preview width still applies immediately and is written with `{ "previewWidth" }`. Collapse and switching views do not revert it.

Name, port, host, and ignore stay inside the form. A successful save still replaces the workbench snapshot with the response. The form copies that snapshot back into the fields when the user has not edited them since the last copy. The command-center title still comes from startup meta.

- Collapse on settings hides the form and leaves it mounted. Field text, the port error, and the saved sentence remain. Expand shows them again. Collapse does not rewrite the fields. A later successful save refills them only when the user has not edited since that save started. The header collapse control moves focus to that view's activity button.
- Switching to Explorer unmounts the form and drops that local state. The next entry into settings copies the current snapshot. A missing snapshot still shows the existing empty state, or 无法读取配置 and 重试.
- A transition into settings retries `GET /api/config` when the snapshot is missing and no read is already in flight. Collapse and expand do not.
- A save that started before the switch is not cancelled. On success the snapshot updates. If the form is mounted and the user has not edited it since it last copied a snapshot, the effect refills the fields from the saved snapshot. Text typed after returning stays. If the form is not mounted, the next open shows the saved snapshot.

Startup still requests config once. Read errors, save errors, the width-write error, and 重试 are unchanged.

Escape does not change the view, the collapsed flag, or the draft. It still closes Quick Open when that dialog is open, and it still closes the status-bar width menu.

## Testing

`SettingsPane` tests stay. Go tests and the config client stay. The gear uses `currentColor`, so the icon color test needs no new token.

`WorkbenchApp.settings.test.tsx` opens settings from the activity-bar button named `设置`. Both activity buttons expose `aria-expanded` and `aria-controls` for the sidebar. Nothing exposes `aria-pressed` for this chrome. The settings button comes after Explorer in the activity bar.

Rewrite these behaviors:

- With settings visible, the column name and header are `设置`, Expand all and Collapse all are absent, and the collapse control is `Collapse settings`. Explorer's `aria-expanded` is false. Settings' `aria-expanded` is true.
- Activating `设置` again collapses the sidebar. The form is not in the accessibility tree. Activating `设置` again expands it, and the unsaved name is still there.
- Activating Explorer while settings is visible shows the tree, keeps expanded directories, and drops the unsaved name. Opening settings again shows the saved name.
- While collapsed on Explorer, `设置` opens settings. Explorer only expands the tree.
- While collapsed on settings, Explorer opens the tree and drops the unsaved name.
- After Escape closes Quick Open or the width menu, settings stays open and the draft remains. A further Escape does not close settings.

Width changes, save, a failed read with 重试, and a late config response keep their assertions. Only the control used to open settings changes.

## README

In the Workbench section, replace the settings bullet. Settings is the bottom activity-bar icon and shares the sidebar slot with Explorer. One view is visible at a time. The icon of the visible view collapses the sidebar, and that same icon expands it. The other icon switches views, and from a collapsed sidebar it also opens the column. Collapse keeps unsaved workspace fields. Switching to Explorer drops them. Escape does not close settings. Preview width still applies immediately. Name, port, host, and extra ignore patterns are still saved to `.mino/config.toml` and apply on the next start. The port field still shows the file value, and `--port` still wins for the current process.

Manual smoke step 7 opens settings from the activity bar. The rest of that step is unchanged.

## File impact

| File | Change |
|---|---|
| `web/src/app/WorkbenchApp.tsx` | Activity-bar settings button, `sidebarView`, remove the footer button and the Escape-to-close-settings listener |
| `web/src/components/Icon.tsx` | `settings` gear |
| `web/src/app/WorkbenchApp.settings.test.tsx` | The cases in Testing |
| `README.md` | Workbench bullet and smoke step 7 |

`SettingsPane.tsx`, the API client, the server, and the config file do not change.

## Success criteria

1. The activity bar shows Explorer at the top and 设置 at the bottom. The sidebar has no footer button.
2. One sidebar view is visible at a time. The icon of that view collapses and expands it. The other icon shows its own view, opening the sidebar when it was collapsed.
3. Collapse keeps the workspace draft. Switching to Explorer drops it. Preview width is unaffected either way.
4. Escape does not close settings. Quick Open and the width menu still take Escape first.
5. `npm test` in `web/` covers the cases in Testing.
