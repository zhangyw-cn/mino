# Compact UI Tokens

**Date:** 2026-11-07  
**Status:** Approved for planning  
**Scope:** Visual language for every Mino-owned surface, applied to the current workbench and Markdown viewer, and required for later UI  
**Approach:** Semantic CSS tokens plus the existing interaction classes. Dark is the live theme. Light values are defined and unused.

## Problem

The workbench already follows a VS Code Dark Modern layout, but color, type, and spacing are raw hex and one-off Tailwind sizes copied into components. Chrome is taller than it needs to be (35px title, 48px activity bar, 36px explorer header and breadcrumb). Markdown prose is 15px. Nothing in the source stops the next screen from inventing another palette.

## Goals

1. Keep the workbench layout and every current behavior. Change color, density, and type so the shell is tighter and closer to GitHub Primer dark.
2. Put one semantic token set in `web/src/styles/index.css`, with a dark default and a complete light override.
3. Restyle every Mino-owned surface from those tokens: title bar, activity bar, Explorer, breadcrumb, status bar, Quick Open, empty states, the watch banner, and the Markdown viewer (prose, outline, code, Mermaid chrome).
4. Make later UI use the same tokens and the four existing interaction classes.

## Non-Goals

- A theme switcher, or applying the light values in the browser
- A component library, bundled webfonts, or new features
- Restyling HTML inside the preview iframe
- Changing copy, shortcuts, selection rules, tree-line geometry, preview-width behavior, live reload, or Mermaid’s rendered diagram theme
- Resizable sidebar, tabs, or a clickable breadcrumb

## Decisions

- Layout stays the workbench: activity bar, Explorer, breadcrumb, preview, status bar.
- Chrome gets denser. Prose stays readable at 16px with a 1.6 line height and 16px block spacing.
- Tokens are semantic names only. Components do not receive a raw palette.
- `:root` is dark and is the default. `[data-theme="light"]` overrides the same names. No code sets `data-theme`.
- Keep `mino-icon-button`, `mino-list-row`, `mino-chrome-button`, and `mino-status-chip`. Point them at tokens.
- Retire `--mino-focus`, `--mino-hover-bg`, and `--mino-disabled-fg`.

## Token architecture

Both entries already import `web/src/styles/index.css`. Tokens, the Tailwind 4 `@theme` mapping, and the four interaction classes live only in that file. `web/src/md/viewer.css` keeps Markdown structure and reads the variables. It does not declare colors.

`@theme` exposes the semantic tokens as utilities (`bg-canvas`, `text-fg`, and so on). A component uses those utilities or `var(--mino-…)`.

Selected, hover, and match are three tokens. Hover does not replace a selected row. Focus-visible, including Markdown links, is a 1px ring of the accent at 35% opacity: `box-shadow: 0 0 0 1px color-mix(in srgb, var(--mino-accent) 35%, transparent)`. Disabled controls keep `cursor: not-allowed`, use `--mino-fg-subtle`, and do not take a hover fill. The CSS `:active` state of the four variants uses the same fill as hover. That is separate from the Explorer button’s selected chrome, which is specified below and does not use `--mino-bg-selected`.

## Color

Hover and match are mixed per theme. Every other color is a literal on both themes.

| Token | Dark | Light | Use |
|---|---|---|---|
| `--mino-bg-canvas` | `#0d1117` | `#ffffff` | Title bar, activity bar, preview backdrop, status bar, Mermaid toolbar |
| `--mino-bg-subtle` | `#151b23` | `#f6f8fa` | Sidebar, breadcrumb, code, Mermaid frame |
| `--mino-bg-overlay` | `#151b23` | `#ffffff` | Quick Open and menus |
| `--mino-fg` | `#e6edf3` | `#1f2328` | Primary text, including selected rows |
| `--mino-fg-strong` | `#f0f6fc` | `#1f2328` | Active activity-bar icon |
| `--mino-fg-muted` | `#9198a1` | `#59636e` | Paths, section titles, placeholders, outline |
| `--mino-fg-subtle` | `#6e7681` | `#6e7781` | Disabled text |
| `--mino-border` | `#3d444d` | `#d1d9e0` | Controls |
| `--mino-border-muted` | `#30363d` | `#d8dee4` | Panel splits, tree lines, heading rules |
| `--mino-accent` | `#4493f8` | `#0969da` | Focus, active activity mark, links, pressed tools |
| `--mino-bg-selected` | `#1f3a5f` | `#ddf4ff` | Selected and active list rows |
| `--mino-bg-hover` | `color-mix(in srgb, var(--mino-fg) 8%, transparent)` | `color-mix(in srgb, #d0d7de 48%, transparent)` | Row and button hover |
| `--mino-bg-match` | `color-mix(in srgb, var(--mino-accent) 35%, transparent)` | `color-mix(in srgb, var(--mino-accent) 35%, transparent)` | Quick Open hit marks |
| `--mino-banner-bg` | `#2e2308` | `#fff8c5` | Watch-failure banner |
| `--mino-banner-fg` | `#e3b341` | `#9a6700` | Banner text |
| `--mino-banner-border` | `#9e6a03` | `#d4a72c` | Banner border |
| `--mino-scrim` | `rgb(0 0 0 / 25%)` | `rgb(31 35 40 / 20%)` | Quick Open backdrop |
| `--mino-scrim-strong` | `rgb(0 0 0 / 72%)` | `rgb(31 35 40 / 48%)` | Mermaid fullscreen dimmer. Dark keeps today’s 72% black. |
| `--mino-shadow-overlay` | `0 8px 24px rgb(1 4 9 / 40%)` | `0 8px 24px rgb(31 35 40 / 12%)` | Quick Open and menus |
| `--mino-icon-folder` | `#dcb67a` | `#dcb67a` | Folder icon fill. Same hue on both themes. |
| `--mino-icon-file` | `#6e6e6e` | `#6e6e6e` | Generic file icon fill |
| `--mino-icon-html` | `#e36e6e` | `#e36e6e` | HTML file icon fill |
| `--mino-icon-md` | `#519aba` | `#519aba` | Markdown file icon fill |

The status chip uses `--mino-bg-hover`. It no longer uses a separate white 15% wash. Selected row text stays `--mino-fg`, not white.

## Space, type, radius, height

Spacing tokens are only `--mino-space-1` through `--mino-space-6`: 4, 8, 12, 16, 24, 32. New UI picks from that scale.

| Token | Value |
|---|---|
| `--mino-font-sans` | `ui-sans-serif, system-ui, "Segoe UI", "PingFang SC", "Noto Sans", sans-serif` |
| `--mino-font-mono` | `"Cascadia Code", ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace` |
| `--mino-text-caption` | 11px |
| `--mino-text-ui` | 12px |
| `--mino-text-body` | 13px |
| `--mino-text-prose` | 16px |
| `--mino-leading-prose` | 1.6 |
| `--mino-radius-control` | 6px |
| `--mino-radius-icon` | 4px |
| `--mino-height-titlebar` | 32px |
| `--mino-height-activity` | 40px |
| `--mino-height-header` | 28px |
| `--mino-height-control` | 22px |
| `--mino-height-row` | 22px |
| `--mino-height-row-lg` | 28px |
| `--mino-height-status` | 22px |
| `--mino-sidebar-width` | 260px |

Panels and list rows have no radius. Inputs, Quick Open, menus, code blocks, and the Mermaid frame use `--mino-radius-control`. Icon buttons and small toolbar buttons use `--mino-radius-icon`.

No webfonts. Chrome and prose use the sans stack. Code uses the mono stack.

## Workbench

Page background, title bar, activity bar, and status bar use canvas. The page min-width stays 680px. The grid is `40px min(260px, 32vw) 1fr` when the sidebar is open, and `40px 0 1fr` when it is collapsed.

| Region | Treatment |
|---|---|
| Title bar | 32px. Brand mark is 16px, radius 4, control border. Command Center stays `min(600px, 70vw)`, centered, 22px tall, radius 6, canvas fill, control border. Hover and focus use the accent border. |
| Activity bar | 40px wide. The Explorer button is 40px tall. Inactive icon is muted at 20px. Active state is a 2px accent bar and a strong icon, with no solid fill behind the icon. |
| Explorer header | 28px, caption size, semibold, muted, uppercase, 0.04em tracking. |
| Tree | Rows are 22px and body size. Indent stays 16px. Lines use the muted border. |
| Breadcrumb | 28px, UI size, subtle background. Empty copy stays “No file selected” in muted text. |
| Status bar | 22px, UI size, canvas. Width menu uses overlay, control radius, and 22px rows. |
| Banner | One line under the title bar. Banner tokens. Copy stays “Live reload unavailable — refresh manually”. |
| Empty preview | Existing copy. Primary line uses `--mino-fg`, supporting line uses muted. The pane behind the iframe uses canvas. The iframe element keeps `bg-white`, so a user document that does not set its own background stays white. |

## Quick Open

The dialog’s top edge sits on the 32px title bar. Width stays `min(600px, 70vw)`. Surface is overlay, control border, control radius, overlay shadow. The scrim uses `--mino-scrim`. The query row is 32px; result rows are 28px. The file name is body size, the parent path is UI size and muted. The active row uses the selection token. Hit marks use the match token and inherit text color. Empty copy is unchanged.

## Markdown

Prose padding stays 24px 32px 56px. The column gap stays 24px. Body text is 16px with a 1.6 line height. Headings use `--mino-fg`. Paragraphs, lists, quotes, tables, and code blocks keep a 16px bottom margin.

| Element | Treatment |
|---|---|
| h1 | 32px, weight 600, line-height 1.25, margin 24px 0 16px, 8px bottom padding, muted-border rule |
| h2 | 24px, same margin, padding, rule, and weight |
| h3 | 20px, weight 600, line-height 1.25, margin 24px 0 8px, no rule |
| h4–h6 | 16px, weight 600, margin 24px 0 8px, no rule |
| Links | Accent, underlined |
| Inline code | 0.85em, mono, subtle background, icon radius, foreground color |
| Code block | Subtle background, muted border, control radius, 16px padding, 13px mono |
| Quote | 4px muted border, muted text, 16px left padding |
| Table | Muted borders. Header background is subtle. Alternating rows use the hover token. |
| Outline | 12px, muted. Active item is foreground text plus a 2px accent border. Active background stays transparent. Title matches the Explorer header. |
| Mermaid chrome | Frame is subtle, muted border, control radius. Toolbar is canvas with 4px 8px padding. Buttons are UI size and icon radius. The pressed button’s border is accent. Fullscreen chrome uses the same tokens. |

Mermaid’s own `theme: "dark"` for the rendered diagram stays. Wheel-zoom, pan, and fullscreen behavior stay.

## Rules for later UI

1. Use the semantic tokens. Do not write a raw color in a component or in `viewer.css`.
2. A clickable control uses one of the four interaction classes. A fifth class requires a spec change.
3. Space comes from the six-step scale. Bar and row heights come from the height tokens.
4. Do not style previewed user HTML. Do not set `data-theme`. Every new token still needs both a dark and a light value.

Copy, shortcuts, tree geometry, and selection behavior are unchanged by this design.

## Error and empty states

No new paths. Restyle only.

| Situation | Treatment |
|---|---|
| Tree failed to load, empty catalog, Quick Open with no hits, no file selected | Existing copy, muted text |
| Watch unavailable | Banner tokens, existing copy |
| Disabled Explorer actions | Subtle text, not-allowed cursor, no hover fill |
| Previewed user HTML | Untouched |

## Testing

- Update `web/src/styles/interactive-variants.test.tsx` so it expects the new token names on both `:root` and `[data-theme="light"]`, expects the four variants to reference `var(--mino-…)`, and stops expecting `#0078d4` and `#04395e`.
- Update `StatusBar` assertions that require `bg-[#181818]` and `text-[#cccccc]` so they require the token utilities instead.
- Add a source check over `web/src`: outside the `:root` and `[data-theme="light"]` blocks in `index.css`, and outside test files, reject hex colors and `rgb(` / `hsl(` literals in components and `viewer.css`.
- Leave behavior tests (selection class, Quick Open, preview width) as they are, except assertions that fail only because a class string changed.
- Run `npm test` in `web/`. Confirm the light values exist in CSS. Do not add a switcher test or a browser end-to-end test.
- After `npm run build`, walk the existing manual smoke in the root README: Explorer open, Quick Open, Markdown outline and width, refresh restore, companion-asset reload, and the watch-failure banner. Confirm the new heights and colors on those screens.

## File impact

No Go, API, catalog, or watcher changes. Rebuilding the UI refreshes the committed `internal/ui/dist` assets, which is the existing publish path.

| File | Change |
|---|---|
| `web/src/styles/index.css` | Tokens, `@theme`, variant classes |
| `web/src/app/WorkbenchApp.tsx` | Chrome sizes and token utilities |
| `web/src/features/explorer/ExplorerTree.tsx` | Row height and token colors, including tree lines |
| `web/src/features/quick-open/QuickOpen.tsx` | Overlay, row height, match mark |
| `web/src/features/status-bar/StatusBar.tsx` | Token utilities |
| `web/src/features/preview/PreviewPane.tsx` | Empty-state colors |
| `web/src/md/viewer.css` | Prose, outline, and Mermaid chrome via tokens |
| `web/src/components/Icon.tsx` | File-type fills read the icon tokens |
| Matching `*.test.tsx` files | Assertions above |

## Success criteria

1. With no `data-theme` attribute, the workbench and Markdown viewer render in the dark values above.
2. Title bar 32, activity bar 40, Explorer header and breadcrumb 28, tree rows 22, status bar 22, sidebar 260.
3. Markdown body is 16px / 1.6, with the heading sizes in the table, and block spacing still 16px.
4. `[data-theme="light"]` defines every token and nothing sets it.
5. `npm test` passes, including the raw-color check.
6. Manual smoke behavior matches the README. Only color and density differ.
