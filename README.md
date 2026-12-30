# Mino

Mino is a local workbench for self-contained HTML apps and Markdown notes. Point it at a directory to browse, search, and preview its `.html` / `.htm` **and** `.md` files.

The UI is a VS Code–like shell: Explorer tree, Command Center, iframe preview, and a status bar. Files under the workspace are watched; the tree and the open preview update without a full page refresh.

## Install

Requires Go 1.24.4 or later, plus Node.js 20+ when building the UI from source.

The browser UI lives under `web/` and is embedded into the Go binary. From a clean checkout you **must** build it before `go test`, `go build`, `go run`, or `go install` from this tree:

```sh
cd web && npm ci && npm run build
cd ..
go install ./cmd/mino
```

`npm run build` writes hashed assets into `internal/ui/dist` (committed so module installs can embed a working UI). Frontend development (dev server, Vitest) is documented in [web/README.md](web/README.md).

Published module installs (`go install github.com/zhangyw-cn/mino/cmd/mino@latest`) only include a usable UI when the tagged commit contains those built `internal/ui/dist` assets. Prefer installing from a release tag that includes them, or build from a clone as above.

Mino builds and runs on macOS and Linux. The Windows code paths (lock, detach) exist but are not tested end to end, and the tree does not currently cross-compile for Windows: `internal/llm` uses a unix-only file flag.

## Usage

```sh
mino serve  [dir] [--port N]   # run in the foreground until Ctrl+C
mino start  [dir] [--port N]   # run in the background and print the URL
mino stop   [dir]              # stop this workspace's background process
mino status [dir]              # report whether this workspace is running
mino help
```

The directory defaults to the current working directory. `--port` overrides the configured port for the current run; use `0` to select an available port automatically. Subcommands are required: the older `mino [dir]` form is no longer accepted.

`mino serve` prints the local URL and runs until interrupted with Ctrl+C. `mino start` starts the same server in the background, prints its URL, and returns to the shell; the process keeps running after that terminal closes, and its output is appended to `.mino/run/mino.log`.

```sh
$ mino start ./example
http://127.0.0.1:52341/
$ mino status ./example
running (pid 12345) http://127.0.0.1:52341/ since 2026-11-24T21:30:12+08:00
$ mino stop ./example
stopped ./example (pid 12345)
```

Mino allows one process per workspace. The process that starts first holds `.mino/run/lock`, an OS file lock, and writes `.mino/run/state.json` with its pid and URL. Starting the same workspace again with `mino start` prints that URL and exits 0 instead of starting a second server; `mino serve` on a workspace that is already running reports the URL and exits 1. The OS releases the lock when the process exits, so a crash never leaves the workspace locked. Different workspaces run independently.

The lock file stays behind after `stop`: it is never unlinked, because unlinking a lock file that another process could open would let two servers serve one workspace. Removing `.mino/run` while mino runs drops that guarantee, so stop it first.

Mino does not open a browser for you: copy the printed URL (for example `http://127.0.0.1:52341/`) and open it manually.

### Try the bundled examples

```sh
go run ./cmd/mino serve ./example
# or, if already installed: mino serve ./example
```

The `example/` tree has a few self-contained HTML apps (`hello.html`, `tools/`, `notes/`, `playground/`) plus `docs/sample.md` for browsing, search, and iframe preview. First run creates `example/.mino/` locally; that directory is gitignored.

### Configuration

On first use, Mino creates `<dir>/.mino/config.toml`:

```toml
name = "my-apps"
port = 0
host = "127.0.0.1"
ignore = ["archive/**"]
preview_width = "wide"
fulltext_index = false
fulltext_max_file_bytes = 4194304
fulltext_max_total_bytes = 209715200
```

- `name`: workspace name shown in the Command Center
- `port`: listening port; `0` asks the OS for a free port
- `host`: listening address
- `ignore`: additional root-relative glob patterns to exclude
- `preview_width`: Markdown preview width, `standard` (标宽), `wide` (较宽), or `full` (全宽). Missing or unrecognized values read as `wide`.
- `fulltext_index`: build a content index for HTML and Markdown, used by the Search view. Saved changes apply immediately
- `fulltext_max_file_bytes`: largest file indexed; Markdown is capped after rendering to HTML
- `fulltext_max_total_bytes`: cumulative cap on extracted text
- `icon`: optional custom workspace icon; without an `[icon]` table the icon follows the workspace name. See [docs/config.md](docs/config.md) and [Install as app](#install-as-app)

`.mino`, `.git`, `.hg`, `.svn`, and `node_modules` (including nested copies) are always ignored.

## Install as app

Mino can be installed as a standalone desktop app from a supported desktop browser (for example Chrome or Edge). Mino still does not open a browser for you: open its URL manually first.

- **Use a fixed port.** An installed app launches the exact origin (scheme, host, and port) it was installed from. Set `port` to a fixed value in `.mino/config.toml` (for example `port = 52341`) or through the 工作区 port field, restart Mino, then open that URL and install. The default `port = 0` can pick a different port on every start, so an installed entry is not guaranteed to connect. Give each installed workspace its own fixed port; that makes it a separate origin and therefore a separate desktop entry.
- **Icon.** Each workspace icon is one of 12 background colors combined with one of 36 built-in glyphs or with 1–2 letters or digits, chosen under **设置 → 工作区 → 图标** (Settings → Workspace → Icon). By default it takes the first 1–2 letters or digits of the running workspace name and picks a background color for the workspace. Saving a valid icon updates the current browser tab's icon immediately; a changed `name`, and the default icon that follows it, takes effect after Mino restarts. The `[icon]` table is documented in [docs/config.md](docs/config.md).
- **Install icons are prepared on first open.** The server always supplies SVG icons; on the first page load, and whenever the icon version changes, the browser rasterizes them and uploads the 192×192, 512×512, and other install PNGs to `.mino/icon/`. The manifest link is then updated to include them. If the install icon does not appear (or the prompt is missing a size), refresh the page and try installing again. A failed PNG generation does not break the workbench, but the PNG install sizes can stay unavailable until a later successful load.
- **Updating an installed app's icon is up to the browser.** Saving a new icon changes the tab immediately, but the browser may keep showing the old icon for an already installed desktop entry; remove the app and install it again to get the current icon.
- **No offline mode.** Mino does not register a service worker; the installed app needs Mino to be running at that origin.
- **Cleanup.** Each icon version is kept under `.mino/icon/` so an already installed entry can still load its icons. Old versions are not removed automatically; delete `.mino/icon/` when you want to clean them up. The current version's files are regenerated the next time a browser opens the workspace.

## Workbench

- **Explorer** lists catalogued HTML and Markdown files. Collapse it from the activity bar.
- **Settings** (设置) is the bottom activity-bar icon. It shares the sidebar slot with Explorer, and only one of those views is visible at a time. The settings sidebar lists 预览, 工作区, and 模型. The main column shows the selected category: preview width, or the workspace fields, including the 图标 group between 服务 and 忽略规则. Opening settings selects 预览. The icon of the visible view collapses the sidebar; that same icon expands it and returns to the same category. The other icon switches views, and from a collapsed sidebar it also opens the column. Collapse keeps the category and unsaved workspace fields, and shows the file preview again. Switching to Explorer drops the draft. Escape does not close settings. Preview width applies immediately. The icon applies immediately and is shared by the tab and install icon; see [Install as app](#install-as-app). Name, port, host, and extra ignore patterns are saved into `.mino/config.toml` and apply the next time mino starts. The port field shows the file value; `--port` still wins for the current process. The keys, defaults, and when each value applies are listed in `docs/config.md`. Model connection fields and the HTML script are documented in `docs/llm.md`.
- **Command Center** (top bar) shows the workspace name. Click it, or press **Ctrl/Cmd+E** or **Ctrl/Cmd+P** (also works while the preview iframe is focused), to open **Quick Open**.
- **Quick Open** fuzzy-filters by filename. An empty query lists session recents (up to 10). Enter or click opens the file, expands its tree ancestors, and closes the overlay. Escape dismisses it.
- **Search** (全文搜索) is the second activity-bar icon. **Ctrl/Cmd+Shift+F** opens it and focuses the query. A second press folds it when focus is already in the box. It searches the visible text of HTML and Markdown: typing queries after 250ms, whitespace-separated words are AND, and a quoted span is a phrase. A single Latin word of two or more characters also matches terms it prefixes, and a single CJK character matches any word that contains it. Results are grouped by file, with a match count and up to five highlighted lines. Click a file row to expand or collapse it; Enter or a snippet opens the file. The index is off until you turn it on under Settings → Workspace → Full-text search; saving applies immediately. While it is off, the pane explains that and offers a button that jumps to the switch. See [docs/search.md](docs/search.md).
- **Preview** loads the selected file in an iframe. Clicking the already-open file does not reload it. Markdown-to-Markdown clicks reuse the viewer document and show the new HTML immediately; highlight, formulas, and Mermaid finish after that. Breadcrumbs show the relative path.
- **Live reload** watches the workspace. Added / removed / changed files update the tree; a change to the open Markdown file refetches in the existing viewer and keeps the previous body until the fully enhanced replacement is ready; a change to the open HTML file reloads the iframe; a removal clears the preview. If the watcher cannot start, a banner asks you to refresh manually.
- **Same-tab refresh** reopens the file you were previewing. That path is stored in this tab’s `sessionStorage` under `mino-open-path`. A new tab on `/` starts with no file selected.

The status bar is visible at the bottom. For `.md` files it exposes 标宽 / 较宽 / 全宽 (960px / 1400px / fill); the default is 较宽. The choice is stored in `.mino/config.toml` as `preview_width` and applies to all Markdown files. The 预览 category edits the same value.

### Manual smoke (after UI changes)

With `cd web && npm run build` then `go run ./cmd/mino serve ./example --port 52341`:

1. Open `hello.html` from Explorer; iframe shows content.
2. Ctrl/Cmd+P (with focus in the workbench **and** after focusing inside the preview iframe) opens Quick Open; type `timer`, Enter opens `tools/timer.html`.
3. Open `docs/sample.md`; outline appears on a wide viewport; status bar width cycles update the preview.
4. Refresh the browser tab; the last preview path restores via `mino-open-path`.
5. With `tools/styled.html` open, edit `tools/styled.css` on disk; the preview reloads.
6. Stop the watcher (or force `watchEnabled=false` via a failing `/api/meta` in tests); banner “Live reload unavailable…” appears.
7. Open 设置 from the activity bar. On 预览, switch the open Markdown file to 全宽, refresh, and confirm the width remains. Open 工作区, save a different workspace name, and confirm the command center keeps the current name until mino is restarted.

## Markdown preview

Markdown is shown through a sanitized viewer (not a raw executable document). The server pre-renders catalog `.md` files to sanitized HTML under `.mino/cache/html/` on workspace scan and when files change (renderer id `markdown-gfm-v4`). The viewer fetches `/api/html/…`, shows that HTML, then runs highlight, KaTeX, and Mermaid client-side. Mermaid on a click renders when the diagram nears the viewport. `/api/raw/` still exposes Markdown source (for tooling); the preview body does not use it.

- **Front matter**: a leading YAML block between `---` lines renders as a metadata card above the body. Fields keep their file order and key names, and a sequence of scalars (such as `tags`) renders as chips. A `title` stays a field, not a page heading. The card adds no outline entries; its visible text is indexed by full-text search. An empty block is hidden, and malformed YAML, an unclosed block, or a non-mapping block falls back to normal Markdown.
- **Outline**: `h1`–`h3` on the right (wide viewports); click-to-scroll and scroll spy. Narrow viewports start collapsed.
- **Mermaid** (` ```mermaid ` fences): per-diagram **Code** / **Preview** (default Preview). Code is read-only fence source. Inline Preview fits the diagram to the column (no zoom). **Fullscreen** opens an in-viewer overlay where wheel-zoom (cursor-centered) and drag-pan use a viewBox camera (up to 4×); Reset restores the contained view, Close leaves fullscreen. Escape also closes fullscreen.

## Security

**Only use workspaces you trust.** Previewed HTML files are served from the same origin as the Mino UI and run inside an iframe without a `sandbox` attribute, so they keep access to `localStorage`, cookies, and the same origin's endpoints. That means a previewed page can call `/api/*` (including `/api/raw/*.md` for catalog Markdown source and `/api/html/…` for pre-rendered Markdown HTML) and read any file exposed under `/apps/*`, and it can read or overwrite browser storage belonging to other apps in the same workspace. This is deliberate: sandboxing would break the self-contained apps Mino exists to run, which commonly persist state in `localStorage`. Workspace HTML can ask Mino to perform one outbound text HTTP call; see `docs/http.md`.

The same-origin surface also includes `GET /api/fulltext`: a previewed page can read the visible text of any HTML or Markdown file in the workspace by searching for it. That is the same exposure as `/api/raw/` for Markdown source, so the trust requirement is unchanged.

Allowlisted companion files are served from the same origin under `/apps/` as well. That includes `json` and `wasm` on the allowlist, so treat config or build artifacts in the workspace as readable by any previewed HTML app.

Markdown sanitization is not a security boundary for untrusted files. Only preview Markdown from trusted workspaces.

Mino has no authentication and is intended for local use, binding to `127.0.0.1` by default. Do not change `host` to a public or LAN address unless you understand the exposure.

As a mitigation against DNS rebinding, requests are rejected with `403` unless the `Host` header names the configured `host`, `localhost`, or a loopback address. When you bind to a non-loopback `host`, reach the server through exactly that host value.

## Limitations

HTML apps may load companion files from the workspace through relative URLs (the browser requests `/apps/<dir>/…`). Mino serves a fixed allowlist: `png` `jpg` `jpeg` `gif` `webp` `svg` `ico` `css` `js` `mjs` `woff` `woff2` `ttf` `otf` `json` `wasm`. Paths with a `.`-prefixed segment, ignore matches (including `.git` / `.mino` / `node_modules`), and other extensions 404.

Companion files do not appear in Explorer or Quick Open. Site-root URLs like `/images/x.png` are not mapped onto the workspace. Changing a CSS file that the open HTML references reloads the preview; files only mentioned inside that CSS (for example `url(bg.png)`) do not.

Search covers HTML and Markdown only: `.js`, `.css` and companion assets are never indexed. Markdown is indexed from the prerendered HTML, so bumping the renderer id rebuilds those entries automatically.
