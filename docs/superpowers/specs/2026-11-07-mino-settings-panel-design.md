# Settings Panel

**Date:** 2026-11-07  
**Status:** Pending spec review  
**Scope:** A settings form opened from the bottom of the Explorer sidebar, editing Markdown preview width and the workspace fields in `.mino/config.toml`  
**Approach:** The Explorer column swaps its tree for the form. Preview width applies immediately and is stored in the config file. Workspace fields are saved explicitly and apply on the next process start.

## Problem

Markdown preview width is the only workbench preference, and it lives in `localStorage` under `mino-md-preview-width`. Previewed HTML runs on the same origin, so it can read or overwrite that key. Workspace name, port, host, and ignore already live in `.mino/config.toml`, but the workbench cannot show or edit them. Both belong in one settings form, and the workbench should stop storing its own preferences in `localStorage`.

## Goals

1. Open settings from a button at the bottom of the Explorer sidebar. The button replaces the file tree with the form, and a second click restores the tree.
2. Edit preview width (标宽 / 较宽 / 全宽) from that form and from the existing status-bar menu. Both edit one value. The preview updates immediately, and the value is stored as `preview_width` in `.mino/config.toml`.
3. Edit workspace name, port, host, and extra ignore patterns in the same form. Save writes `.mino/config.toml`. Those four fields apply only after mino is started again.
4. Remove workbench reads and writes of `localStorage` for preview width.

## Non-Goals

- Hot-reloading name, port, host, or ignore in the running process
- A restart button, or changing the port the current process is listening on
- Persisting sidebar collapse, outline collapse, or Quick Open recents
- Changing `sessionStorage` key `mino-open-path`
- Touching `localStorage` used by previewed HTML apps, including the examples
- Showing or editing the built-in ignore patterns (`.mino`, `.git`, `.hg`, `.svn`, `node_modules`)
- A theme switcher, or any new preference beyond preview width and the four workspace fields
- Preserving comments or unrecognized keys in `config.toml`

## Decisions

- The form lives in the Explorer column. The activity bar stays a single Explorer control.
- `GET /api/config` and `PATCH /api/config` read and write the config file. They do not report or change the listen address of this process. A `--port` flag still overrides the listen port for this run only.
- Preview width and workspace fields use different PATCH bodies so one cannot clobber the other.
- Any successful write rewrites the whole file from the known fields. Comments and unknown keys are dropped.
- The title shown in the command center still comes from startup `/api/meta`. Saving the file does not change it.
- A previewed page can call the new API, same as every other `/api/*` route. That stays inside the existing same-origin trust model.

## Config file

`.mino/config.toml` gains `preview_width`:

```toml
name = "my-apps"
port = 0
host = "127.0.0.1"
ignore = ["archive/**"]
preview_width = "wide"
```

`preview_width` is `standard`, `wide`, or `full`. Missing or unrecognized values read as `wide`. The file is left unchanged until a successful PATCH. The next successful write stores the normalized value.

`ignore` is the extra glob list only. Missing and empty load as no extra patterns. A workspace save with no patterns stores an empty list. Reloading that file yields no extra patterns.

Name and host are stored with surrounding whitespace removed. Port `0` stays `0` and still means “ask the OS for a port on the next start.”

If the file is missing, load creates the same default file as today, with `preview_width = "wide"`. If the file exists but cannot be parsed, load fails and nothing is written.

## API

JSON fields are camelCase, matching `/api/meta`.

`GET /api/config` returns the file:

```json
{
  "name": "my-apps",
  "port": 0,
  "host": "127.0.0.1",
  "ignore": ["archive/**"],
  "previewWidth": "wide"
}
```

The `port` is the number in the file, including when this process was started with `--port`.

`PATCH /api/config` applies only the fields present in the body, then writes every known field. The response is the stored config, in the same shape as GET.

- A preview-width change sends `{ "previewWidth": "full" }`.
- Workspace save sends `{ "name", "port", "host", "ignore" }` and omits `previewWidth`.
- A body with no recognized fields does not write, and returns 400 `{"error":"没有要保存的字段"}`.
- Unknown JSON fields are ignored.

Writes are serialized. The server writes a temporary file in `.mino` and renames it over `config.toml`. Validation failure or a parse failure leaves the existing bytes in place.

Validation:

| Field | Rule | Error |
|---|---|---|
| `name` | Required on a workspace save. Trimmed value must be non-empty | 名称不能为空 |
| `port` | Integer from 0 through 65535 | 端口须为 0 到 65535 的整数 |
| `host` | Required on a workspace save. Trimmed value must be non-empty | 监听地址不能为空 |
| `ignore` | Each line is trimmed. A blank line is dropped. Each remaining entry is a valid doublestar pattern | 第 N 条不是合法的 glob：`<pattern>` |
| `previewWidth` | `standard`, `wide`, or `full` | 预览宽度无效 |

`N` is the 1-based index in the list after blank lines are removed. The error body is `{"error":"<message>"}` with status 400. A file that cannot be parsed returns 500 `{"error":"无法读取配置"}`. A rename or write failure returns 500 `{"error":"无法写入配置"}`. Neither replaces the existing file. A missing file is created from defaults and is not an error.

## Data flow

The workbench starts preview width at `wide` and requests `GET /api/config`. When that returns, it stores the workspace snapshot and the preview width, then posts the existing `md-preview-width` message to the Markdown iframe.

The Markdown viewer does not read `localStorage`. It sets `data-md-width` to `wide`, then applies a parent message. If the saved width is not 较宽, the first paint can flash 较宽 until the message arrives.

Changing width from the form or the status bar updates the in-memory width and the iframe immediately, then sends the one-field PATCH. A newer change supersedes an in-flight PATCH: only the latest request may set or clear the width error. The status-bar menu remains, and it is still hidden unless the open file is Markdown. The settings radios stay available either way. Changing width does not reload the iframe. The status-bar button has `title` 预览宽度未能写入配置 only while that error is set.

Opening settings copies name, port, host, and ignore from the in-memory snapshot into form state. It does not refetch when that snapshot exists, and it does not copy preview width into the draft. Leaving the form discards the draft. The current preview width stays.

A failed startup GET leaves no snapshot. Opening settings retries GET while the snapshot is still missing. Success stores the snapshot and shows the form. Failure shows 无法读取配置 and a 重试 button, with no editable fields.

A successful PATCH returns the stored config. If a width PATCH succeeds while the snapshot is still missing, that response becomes the snapshot. Opening settings then shows the form immediately and does not GET again.

`.mino` stays ignored. Saving the config does not refresh the file tree or reload the preview.

## UI

The Explorer column is a header, a scrolling middle, and a bottom button labeled 设置. The button is visible while the sidebar is expanded. `aria-pressed` is true while the form is showing. Activating it again shows the tree. Collapsing the sidebar hides the button with the column. `settingsOpen` is kept across collapse, so expanding the sidebar returns to the same middle.

Escape closes Quick Open when it is open. Otherwise, while settings are open, Escape returns to the tree and discards the workspace draft, including when focus is in a field.

While the form is open, the header title is 设置. Expand all and Collapse all are not rendered. Collapse explorer stays. The tree unmounts. Expanded directories stay in workbench state and come back with the tree.

The width control is a radio group: 标宽, 较宽, 全宽. It shows the workbench’s current preview width.

Workspace fields:

- Name: one line.
- Port: one line of text, parsed when saving.
- Host: one line. Under it, always: 非本机地址会把工作台暴露到网络上。
- Ignore: a multiline box, one pattern per line. Blank lines are dropped on save.

The save button’s adjacent line has three contents:

- Idle and while the save request is in flight: 重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。
- Success: 已保存。重启 mino 后生效。
- Failure: the `error` string from the response. A port string that is not an integer in range never sends; the form uses 端口须为 0 到 65535 的整数. Trim the port text first. The whole remaining string must be a base-10 integer, so `80` and `0` send, and `08` sends as `8`. `1.5`, `80abc`, and an empty string do not send.

The button is disabled while the request is in flight. Editing any workspace field clears both the error and the success sentence, and the idle sentence returns. Starting a save clears them the same way.

On success, the in-memory workspace snapshot becomes the saved name, port, host, and ignore. The command-center title does not change.

A failed width write keeps the new width on this page. Under the radios, and as the status-bar width button’s `title`, show 预览宽度未能写入配置. Refresh loads the file value again. The next successful width write clears that message.

## Error and edge cases

| Situation | Treatment |
|---|---|
| Startup GET fails | Stay on 较宽. Settings shows 无法读取配置 and 重试. No blank form |
| Config file cannot be parsed | GET and PATCH return 500. The file bytes stay. Width can still change on this page, with the width error if the write is refused |
| Port text is not a base-10 integer in range | The form shows 端口须为 0 到 65535 的整数 and does not send. The server rejects an out-of-range JSON number with the same sentence |
| Empty ignore box | Save sends `ignore: []` |
| Width changed while a workspace draft is dirty | PATCH sends only `previewWidth`. The draft stays local |
| Workspace save after a width change | PATCH omits `previewWidth`, so the file keeps the newer width |
| Sidebar collapsed during settings | Form state remains for the next expand. An unsaved draft remains only while the form stays mounted behind the collapsed column |
| This process used `--port` | The field shows and saves the file port. The idle sentence says the command line wins for this run |

Collapsing the sidebar does not unmount the form, so the draft survives collapse. Returning to the tree discards it.

## Testing

Go tests:

- Missing or unrecognized `preview_width` reads as `wide`.
- A preview-width PATCH leaves name, port, host, and ignore as they were in the file.
- A workspace PATCH keeps a valid `preview_width`. An invalid stored value is rewritten as `wide` by that same write.
- Blank name, port outside 0–65535, blank host, and an invalid glob return the messages in the table, and the file bytes are unchanged.
- An unparseable file fails GET and PATCH, and the original bytes remain.
- A missing file is created with defaults.
- `GET /api/config` returns the file port when the test server was constructed after a port override, so the handler is reading the file rather than the listen port.
- A comment and an unknown key in the file are absent after a successful PATCH.

Vitest:

- The 设置 button swaps the tree and the form. The open header is 设置, and Expand all / Collapse all are absent. A second activation restores the tree and its expanded directories.
- Escape returns to the tree when Quick Open is closed, and closes Quick Open first when it is open.
- Leaving without save drops the workspace draft and keeps the current preview width.
- A width change from the radios or the status bar sends only `previewWidth` and does not call `localStorage`.
- Workspace save sends only the four workspace fields.
- A failed startup read renders 无法读取配置 and 重试, and does not render empty inputs.
- A failed save keeps the draft and shows the error beside the button.
- The Markdown viewer boots at `wide` and then follows `md-preview-width`. It does not read `localStorage`.

Remove `readPreviewWidth` and `writePreviewWidth` localStorage helpers rather than leaving them unused. `parsePreviewWidth`, `applyPreviewWidth`, and the postMessage helpers stay.

No browser end-to-end suite. After implementation, the existing README manual smoke still applies, plus: open 设置, change 全宽 and see the open Markdown update, refresh and see that width again, save a workspace name and see the command center keep the old name until restart.

## File impact

| File | Change |
|---|---|
| `internal/config/config.go` | `preview_width` on the struct; save the known fields; create defaults when the file is missing |
| `internal/server/server.go` | `GET` and `PATCH /api/config` |
| `web/src/lib/api.ts` | `fetchConfig` and `patchConfig` |
| `web/src/lib/preview-width.ts` | Drop localStorage read/write. Keep parse, apply, and message helpers |
| `web/src/features/settings/SettingsPane.tsx` | The form |
| `web/src/app/WorkbenchApp.tsx` | Sidebar footer, swap, snapshot, width updates |
| `web/src/features/status-bar/StatusBar.tsx` | Width menu calls the parent. No `localStorage` |
| `web/src/md/MarkdownViewer.tsx` | Boot at `wide`. No `localStorage` |
| Matching Go and Vitest files | The cases above |
| `README.md` | Settings entry, `preview_width`, and the removal of `mino-md-preview-width` |

Rebuilding the UI refreshes the committed `internal/ui/dist` assets, which is the existing publish path.

## Success criteria

1. With the sidebar open, 设置 swaps the tree for the form and back, and expanded directories survive.
2. 标宽 / 较宽 / 全宽 from either control updates the open Markdown preview without a reload, and a refresh shows the same width from `preview_width`.
3. The workbench and the Markdown viewer do not read or write `localStorage` for this preference.
4. Saving name, port, host, or ignore updates `.mino/config.toml` and leaves the running title and listen port unchanged.
5. Invalid workspace input and an unparseable file do not change the file.
6. `go test` and `npm test` in `web/` cover the cases in Testing.
