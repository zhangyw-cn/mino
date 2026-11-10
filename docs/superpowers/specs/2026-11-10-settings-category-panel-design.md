# Settings Category Panel

**Date:** 2026-11-10
**Status:** Pending spec review
**Scope:** Split settings into a category list in the sidebar and the selected category's fields in the main column
**Approach:** A settings session owns the category and the workspace draft. It stays mounted for the whole settings visit, including while the sidebar is collapsed, and unmounts when the view returns to Explorer. The shell only changes which pane is visible. The preview iframe stays mounted.

This replaces the settings body in [2026-11-08-settings-activity-panel-design.md](2026-11-08-settings-activity-panel-design.md). The activity bar, one-view sidebar, collapse rules, Escape behavior, `GET`/`PATCH /api/config`, and `.mino/config.toml` stay as that spec and [2026-11-07-mino-settings-panel-design.md](2026-11-07-mino-settings-panel-design.md) describe them, except where this document says otherwise.

## Problem

Opening 设置 puts the whole form in the narrow sidebar. The main column keeps showing the file preview. Preview width, workspace name, port, host, and ignore rules need a category list on the left and the selected category's fields on the right.

## Goals

1. The sidebar lists two categories, 预览 then 工作区. Entering settings from Explorer selects 预览.
2. The main column shows only the selected category. 预览 shows preview width. 工作区 shows name, port, host, ignore rules, and save.
3. Switching categories keeps the unsaved workspace draft.
4. Collapsing settings hides the category list and the settings page, shows the file preview again, and keeps the category and the draft. The preview iframe is not recreated.
5. Switching to Explorer drops the draft and the category. The next entry selects 预览.
6. Preview width still applies immediately. Workspace fields are still saved explicitly and still apply on the next start.

## Non-Goals

- A new preference, a settings search box, or a settings keyboard shortcut
- Changing Escape, Quick Open, the status-bar width menu, or the activity-bar button order
- A resizable sidebar or a second sidebar column
- Changing the config file, the Go API, or the config client
- Hot-reloading name, port, host, or ignore
- Unmounting the preview while settings is open

## Layout

The grid stays three columns: activity bar, sidebar, main column.

The sidebar header stays 设置, with Collapse settings as its only action. Expand all and Collapse all stay absent. Under that header, the body is two full-width buttons in this order: 预览, 工作区. Each button uses `mino-list-row`, `h-row`, and left-aligned `text-body` text, with no tree indent. The selected button also uses `mino-selected` and `aria-current="true"`. The other button has neither. These buttons do not use `aria-pressed`. Clicking the already selected category changes nothing.

The main column has two stacked stacks:

- The file stack: the existing path header and `PreviewPane`.
- The settings stack: a header strip in the same pattern as the path header (`h-header`, bottom border, `text-ui`), whose text is the current category name, then that category's fields. The header is a `span`, not a button and not a heading.

While settings is expanded (`sidebarView` is settings and the sidebar is not collapsed):

- The file stack has the `hidden` attribute and `inert`. It stays mounted.
- The settings stack is visible.
- The path header is not in the accessibility tree.

While settings is collapsed:

- The sidebar column stays collapsed with its existing `invisible`, zero width, `aria-hidden`, and `inert` treatment. The category list is not in the accessibility tree.
- The settings stack has `hidden` and `inert`. It stays mounted.
- The file stack is visible again. Its path text is whatever it was before settings opened: the open path, or No file selected.
- The view remains settings, so the file tree stays unmounted.

Entering settings from Explorer expands the sidebar, mounts a new session, and selects 预览. Activating 设置 again, or activating Collapse settings, only collapses. Focus still moves to the 设置 activity button. Activating 设置 while collapsed expands the same session and shows the category that was selected before the collapse. Activating Explorer unmounts the session, shows the tree, and shows the file stack.

The status bar stays visible. Escape still does not change the view, the collapsed flag, the category, or the draft. It still closes Quick Open first, then the status-bar width menu. While the file stack is inert, the preview iframe does not receive keys. Quick Open still opens from the command center.

## Session

`SettingsSession` is mounted around the activity bar, the sidebar, and the main column if and only if `sidebarView` is settings. While it is mounted it provides the session state. Collapsing does not unmount it. Switching to Explorer unmounts it, and those three columns render with no session. The category list and the settings stack render only inside a mounted session.

The session stores:

- `category`: `preview` or `workspace`. The initial value is `preview`.
- Draft fields: name, port text, host, and ignore text.
- `saving`, the status sentence, and `editedSinceSnapshot`.

On mount, and whenever a newer workspace snapshot arrives, the session copies name, port, host, and ignore into the draft when `editedSinceSnapshot` is false. Port is copied with `String(port)`. Ignore is copied as one pattern per line. That copy leaves the flag false. An edit sets the flag and sets the status sentence back to the idle sentence. A local port failure sets the port-error sentence and leaves the flag as it was. Once the port check passes, starting the request sets the flag false, sets the status sentence to the idle sentence, and sends. A failed save sets the flag true again and shows the error, so a later snapshot does not overwrite the draft. A successful save leaves the flag false and shows the saved sentence, so the snapshot from the response may refill the draft.

`loadConfig` stays in the workbench. A transition into settings still requests `GET /api/config` only when the snapshot is missing and no read is in flight. Collapse, expand, and category changes do not read. Preview width stays in the workbench. Collapse, category changes, and leaving settings do not revert it.

Save uses the current port check and the current `onSave` body: `{ name, port, host, ignore }` with `previewWidth` omitted. A successful response still replaces the workbench snapshot. The command-center title still comes from startup meta. A save that has already started is not cancelled by a category change, a collapse, or a switch to Explorer. If the session is still mounted and the flag is false, the snapshot effect refills the draft. If the session is gone, the next visit copies the snapshot that exists when it mounts. A save that resolves after that mount refills the draft only when the user has not edited since that copy.

## Categories

`SettingsCategoryList` renders the two buttons and writes `category`. It does not own the draft.

`SettingsDetail` renders the settings stack.

**预览.** The preview-width radio group, legend 预览宽度, choices 标宽 / 较宽 / 全宽. Changing a radio updates the workbench width immediately and sends `{ previewWidth }`. The workspace draft stays as it is. A width-write failure renders the alert 预览宽度未能写入配置 under the radios. The status-bar width button keeps that sentence as its `title` for as long as the error is set, including while 工作区 is showing and while settings is closed. The next successful width write clears it. The radios stay enabled during a workspace save. This category renders the radios even when the workspace snapshot is missing.

**工作区.** When the snapshot is missing and `loadError` is set: an alert 无法读取配置 and a 重试 button, and no text fields. 重试 calls the existing retry. When the snapshot is missing and there is no load error yet, the category body is empty. When the snapshot exists: the current name, port, host, and ignore fields, the host warning 非本机地址会把工作台暴露到网络上。, the save button, and the status sentence. Labels, idle sentence, saved sentence, and port error stay the sentences in `SettingsPane` today:

- Idle, including while the save is in flight: 重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。
- Success: 已保存。重启 mino 后生效。
- Local port failure: 端口须为 0 到 65535 的整数. Nothing is sent.
- Save failure: the error message. The draft remains.

During a save, the four fields and the save button are disabled. If the user is on 预览 while that save is in flight, those controls are still disabled when 工作区 is shown again, until the save finishes.

Controls for the category that is not current are not rendered, so they are absent from the accessibility tree. The workspace draft remains in the session either way.

## Testing

Go tests, the config client, and the config file format stay as they are.

Replace `SettingsPane` tests with session tests that render `SettingsCategoryList` and `SettingsDetail` under one session. Keep the current field coverage: retry without inputs, immediate width change, workspace save body, invalid port, status sentence after an edit, disabled fields during a save, radios staying enabled, draft surviving a newer snapshot, an untouched form copying a newer snapshot, the host warning, and the width error. Add:

- On 预览, the workspace textboxes and 保存 are absent.
- After editing 名称 on 工作区, switching to 预览 and back leaves that name in place.

`WorkbenchApp.settings.test.tsx` still opens settings from the activity button named 设置. Both activity buttons keep `aria-expanded` and `aria-controls="sidebar"`. Neither uses `aria-pressed`. 设置 still follows Explorer in the tab order. Rewrite the open-settings assertions:

- The sidebar name and header are 设置. Expand all and Collapse all are absent. The collapse control is Collapse settings. The category buttons are 预览 then 工作区. 预览 has `aria-current="true"` and `mino-selected`. The settings header span reads 预览. The width radios are present. 名称 is absent. The path header is not in the accessibility tree.
- Activating 工作区 moves `aria-current` and `mino-selected`, sets the settings header to 工作区, and shows the four fields and 保存. The width radios are absent. Activating 预览 again shows the radios, and the workspace draft is still there.
- Activating 设置 again removes the category list and the settings stack from the accessibility tree and shows the path header. The preview iframe element is the same node. Activating 设置 again restores the category from before the collapse and restores the unsaved name. The test opens a file before this check so an iframe exists.
- Activating Explorer shows the tree, keeps expanded directories, and drops the unsaved name. Opening settings again selects 预览. 工作区 then shows the saved name.
- A failed read still leaves the 预览 radios in place. 工作区 shows 无法读取配置 and 重试, with no empty textboxes. 重试 success shows the fields. Collapse and expand do not add another read. A settings open that retries a failed startup read shows the radios first; 工作区 then shows the saved fields and no 重试 when that retry succeeded.
- A failed width write shows its alert on 预览 and on the status-bar button `title`. Saving from 工作区 leaves that alert off the settings stack. Returning to 预览 shows the alert again, and the radio stays on the width the user picked.
- In-flight workspace saves, a late config response, and Escape closing Quick Open and the width menu before it does anything else keep their current outcomes. Tests reach 名称 by activating 工作区 first. Escape does not change the category or the draft.

README Workbench settings bullet becomes:

> **Settings** (设置) is the bottom activity-bar icon. It shares the sidebar slot with Explorer, and only one of those views is visible at a time. The settings sidebar lists 预览 and 工作区. The main column shows the selected category: preview width, or the workspace fields. Opening settings selects 预览. The icon of the visible view collapses the sidebar; that same icon expands it and returns to the same category. The other icon switches views, and from a collapsed sidebar it also opens the column. Collapse keeps the category and unsaved workspace fields, and shows the file preview again. Switching to Explorer drops the draft. Escape does not close settings. Preview width applies immediately. Name, port, host, and extra ignore patterns are saved into `.mino/config.toml` and apply the next time mino starts. The port field shows the file value; `--port` still wins for the current process.

The following sentence in the status-bar paragraph stays, with the last clause changed to: "The 预览 category edits the same value."

Manual smoke step 7 becomes: Open 设置 from the activity bar. On 预览, switch the open Markdown file to 全宽, refresh, and confirm the width remains. Open 工作区, save a different workspace name, and confirm the command center keeps the current name until mino is restarted.

## Files

| File | Change |
|---|---|
| `web/src/features/settings/SettingsSession.tsx` | New. Category, draft, save, snapshot copy |
| `web/src/features/settings/SettingsCategoryList.tsx` | New. The two category buttons |
| `web/src/features/settings/SettingsDetail.tsx` | New. Header and the active category's fields |
| `web/src/features/settings/SettingsPane.tsx` | Remove after its behavior lives in the session and detail |
| `web/src/features/settings/SettingsPane.test.tsx` | Replace with the session tests |
| `web/src/app/WorkbenchApp.tsx` | Mount the session, hide the file stack, place the two settings parts |
| `web/src/app/WorkbenchApp.settings.test.tsx` | The cases in Testing |
| `README.md` | Settings bullet, status-bar clause, smoke step 7 |

## Success criteria

1. Opening 设置 shows 预览 and 工作区 in the sidebar and preview width in the main column.
2. 工作区 shows the workspace fields, and switching to 预览 and back keeps an unsaved name.
3. Collapsing shows the same preview iframe and the path header, then expands back to the same category and draft.
4. Explorer drops the draft. The next visit starts on 预览.
5. A failed config read is visible on 工作区, and 预览 still edits width.
6. `npm test` in `web/` covers the cases in Testing. Go tests stay green without modification.
