# Compact UI Tokens Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Restyle the Mino workbench and Markdown viewer onto one semantic token set, dark by default, with light values defined and unused.

**Architecture:** `web/src/styles/index.css` owns every color, type, radius, and height token, plus the four existing interaction classes. Tailwind 4 `@theme inline` exposes those tokens as utilities. Components and `viewer.css` reference the utilities or `var(--mino-…)`. Nothing sets `data-theme`.

**Tech Stack:** React 19, Tailwind CSS 4.1, Vitest 3, Vite 6. Tokens live in plain CSS imported by both UI entries.

**Spec:** `docs/superpowers/specs/2026-11-07-mino-ui-tokens-design.md`

## Global Constraints

- Do not change copy, shortcuts, selection rules, tree indent (16px), preview-width behavior, live reload, or Mermaid’s `theme: "dark"`.
- Do not style HTML inside the preview iframe. The iframe element keeps `bg-white`.
- Do not set `data-theme`. Do not add a theme switcher or a component library.
- Do not bundle a webfont.
- Page min-width stays `680px`. Command Center and Quick Open width stay `min(600px, 70vw)`.
- Prose padding stays `24px 32px 56px`. Column gap stays `24px`.
- Selected row text uses `--mino-fg`, not white. Hover does not replace a selected row.
- Clickable controls keep one of `mino-icon-button`, `mino-list-row`, `mino-chrome-button`, `mino-status-chip`.
- Retired names, which must not remain: `--mino-focus`, `--mino-hover-bg`, `--mino-disabled-fg`.

## File map

| File | Responsibility |
|---|---|
| `web/src/styles/index.css` | Tokens, `@theme inline` utilities, four interaction classes |
| `web/src/styles/interactive-variants.test.tsx` | Token contract |
| `web/src/styles/no-raw-color.test.ts` | Rejects hex / `rgb(` / `hsl(` outside token blocks |
| `web/src/app/WorkbenchApp.tsx` | Shell sizes and surfaces |
| `web/src/features/explorer/ExplorerTree.tsx` | Row height, text, tree-line color |
| `web/src/features/quick-open/QuickOpen.tsx` | Overlay, rows, hit marks |
| `web/src/features/status-bar/StatusBar.tsx` | Bar and width menu |
| `web/src/features/preview/PreviewPane.tsx` | Empty-state text |
| `web/src/md/viewer.css` | Prose, outline, Mermaid chrome |
| `web/src/components/Icon.tsx` | File-type fills via tokens |
| `internal/ui/dist`, `internal/ui/viewer_template.html` | Rebuilt embed |

Utility names produced by `@theme inline` (later tasks use these exact names):

| Utility | Token |
|---|---|
| `bg-canvas` | `--mino-bg-canvas` |
| `bg-subtle` | `--mino-bg-subtle` |
| `bg-overlay` | `--mino-bg-overlay` |
| `text-fg` | `--mino-fg` |
| `text-strong` | `--mino-fg-strong` |
| `text-muted` | `--mino-fg-muted` |
| `text-faint` | `--mino-fg-subtle` |
| `border-line` / `text-accent` / `border-accent` | `--mino-border` / `--mino-accent` |
| `border-split` | `--mino-border-muted` |
| `bg-selected` | `--mino-bg-selected` |
| `bg-hover` | `--mino-bg-hover` |
| `bg-match` | `--mino-bg-match` |
| `bg-banner` / `text-banner-fg` / `border-banner-line` | banner tokens |
| `h-titlebar` `w-activity` `h-activity` `h-header` `h-control` `h-row` `h-row-lg` `h-status` `w-sidebar` | height and sidebar tokens |
| `text-caption` `text-ui` `text-body` `text-prose` `leading-prose` | type tokens |
| `font-sans` `font-mono` | font tokens |
| `rounded-control` `rounded-icon` `shadow-overlay` | radius and shadow |

`border-accent` comes from `--color-accent`. `border-line` comes from `--color-line`. Do not invent `border-muted` for the split color; the split utility is `border-split`.

---

### Task 1: Token sheet and variant contract

**Files:**
- Modify: `web/src/styles/index.css`
- Test: `web/src/styles/interactive-variants.test.tsx`

**Interfaces:**
- Consumes: nothing
- Produces: the CSS variables and utilities in the file map. Interaction classes still named `mino-icon-button`, `mino-list-row`, `mino-chrome-button`, `mino-status-chip`. Selected rows use `background-color: var(--mino-bg-selected)` and `color: var(--mino-fg)`.

- [ ] **Step 1: Replace the token assertions**

Replace the first test in `web/src/styles/interactive-variants.test.tsx` with:

```tsx
const THEME_TOKENS = [
  "--mino-bg-canvas",
  "--mino-bg-subtle",
  "--mino-bg-overlay",
  "--mino-fg",
  "--mino-fg-strong",
  "--mino-fg-muted",
  "--mino-fg-subtle",
  "--mino-border",
  "--mino-border-muted",
  "--mino-accent",
  "--mino-bg-selected",
  "--mino-bg-hover",
  "--mino-bg-match",
  "--mino-banner-bg",
  "--mino-banner-fg",
  "--mino-banner-border",
  "--mino-scrim",
  "--mino-scrim-strong",
  "--mino-shadow-overlay",
  "--mino-icon-folder",
  "--mino-icon-file",
  "--mino-icon-html",
  "--mino-icon-md",
];

const SHARED_TOKENS = [
  "--mino-space-1: 4px",
  "--mino-space-2: 8px",
  "--mino-space-3: 12px",
  "--mino-space-4: 16px",
  "--mino-space-5: 24px",
  "--mino-space-6: 32px",
  "--mino-text-caption: 11px",
  "--mino-text-ui: 12px",
  "--mino-text-body: 13px",
  "--mino-text-prose: 16px",
  "--mino-leading-prose: 1.6",
  "--mino-radius-control: 6px",
  "--mino-radius-icon: 4px",
  "--mino-height-titlebar: 32px",
  "--mino-height-activity: 40px",
  "--mino-height-header: 28px",
  "--mino-height-control: 22px",
  "--mino-height-row: 22px",
  "--mino-height-row-lg: 28px",
  "--mino-height-status: 22px",
  "--mino-sidebar-width: 260px",
];

function cssBlock(css: string, selector: string) {
  const match = css.match(new RegExp(selector + "\\s*\\{([^}]*)\\}"));
  if (!match) throw new Error("missing " + selector);
  return match[1];
}

it("defines every semantic token on dark and light", () => {
  const dark = cssBlock(indexCss, ":root");
  const light = cssBlock(indexCss, '\\[data-theme="light"\\]');
  for (const name of THEME_TOKENS) {
    expect(dark, name).toContain(name + ":");
    expect(light, name).toContain(name + ":");
  }
  for (const declaration of SHARED_TOKENS) {
    expect(dark, declaration).toContain(declaration);
  }
  expect(indexCss).not.toContain("--mino-focus");
  expect(indexCss).not.toContain("--mino-hover-bg");
  expect(indexCss).not.toContain("--mino-disabled-fg");
  expect(indexCss).not.toContain("#0078d4");
  expect(indexCss).not.toContain("#04395e");
  expect(indexCss).toContain("background-color: var(--mino-bg-selected)");
  expect(indexCss).toContain("color: var(--mino-fg)");
  expect(indexCss).toMatch(
    /\.mino-status-chip:hover[\s\S]*?background-color:\s*var\(--mino-bg-hover\)/,
  );
  expect(indexCss).toContain("var(--mino-accent)");
  expect(indexCss).toContain("--color-canvas: var(--mino-bg-canvas)");
  expect(indexCss).toContain("--spacing-titlebar: var(--mino-height-titlebar)");
  expect(indexCss).toContain("--spacing-sidebar: var(--mino-sidebar-width)");
});
```

Keep the second test (`marks disabled icon buttons...`) unchanged.

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/styles/interactive-variants.test.tsx`

Expected: FAIL because `--mino-bg-canvas` is absent and `--mino-focus` is still present.

- [ ] **Step 3: Replace `web/src/styles/index.css`**

```css
@import "tailwindcss";

:root {
  --mino-bg-canvas: #0d1117;
  --mino-bg-subtle: #151b23;
  --mino-bg-overlay: #151b23;
  --mino-fg: #e6edf3;
  --mino-fg-strong: #f0f6fc;
  --mino-fg-muted: #9198a1;
  --mino-fg-subtle: #6e7681;
  --mino-border: #3d444d;
  --mino-border-muted: #30363d;
  --mino-accent: #4493f8;
  --mino-bg-selected: #1f3a5f;
  --mino-bg-hover: color-mix(in srgb, var(--mino-fg) 8%, transparent);
  --mino-bg-match: color-mix(in srgb, var(--mino-accent) 35%, transparent);
  --mino-banner-bg: #2e2308;
  --mino-banner-fg: #e3b341;
  --mino-banner-border: #9e6a03;
  --mino-scrim: rgb(0 0 0 / 25%);
  --mino-scrim-strong: rgb(0 0 0 / 72%);
  --mino-shadow-overlay: 0 8px 24px rgb(1 4 9 / 40%);
  --mino-icon-folder: #dcb67a;
  --mino-icon-file: #6e6e6e;
  --mino-icon-html: #e36e6e;
  --mino-icon-md: #519aba;
  --mino-space-1: 4px;
  --mino-space-2: 8px;
  --mino-space-3: 12px;
  --mino-space-4: 16px;
  --mino-space-5: 24px;
  --mino-space-6: 32px;
  --mino-font-sans: ui-sans-serif, system-ui, "Segoe UI", "PingFang SC", "Noto Sans", sans-serif;
  --mino-font-mono: "Cascadia Code", ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace;
  --mino-text-caption: 11px;
  --mino-text-ui: 12px;
  --mino-text-body: 13px;
  --mino-text-prose: 16px;
  --mino-leading-prose: 1.6;
  --mino-radius-control: 6px;
  --mino-radius-icon: 4px;
  --mino-height-titlebar: 32px;
  --mino-height-activity: 40px;
  --mino-height-header: 28px;
  --mino-height-control: 22px;
  --mino-height-row: 22px;
  --mino-height-row-lg: 28px;
  --mino-height-status: 22px;
  --mino-sidebar-width: 260px;
}

[data-theme="light"] {
  --mino-bg-canvas: #ffffff;
  --mino-bg-subtle: #f6f8fa;
  --mino-bg-overlay: #ffffff;
  --mino-fg: #1f2328;
  --mino-fg-strong: #1f2328;
  --mino-fg-muted: #59636e;
  --mino-fg-subtle: #6e7781;
  --mino-border: #d1d9e0;
  --mino-border-muted: #d8dee4;
  --mino-accent: #0969da;
  --mino-bg-selected: #ddf4ff;
  --mino-bg-hover: color-mix(in srgb, #d0d7de 48%, transparent);
  --mino-bg-match: color-mix(in srgb, var(--mino-accent) 35%, transparent);
  --mino-banner-bg: #fff8c5;
  --mino-banner-fg: #9a6700;
  --mino-banner-border: #d4a72c;
  --mino-scrim: rgb(31 35 40 / 20%);
  --mino-scrim-strong: rgb(31 35 40 / 48%);
  --mino-shadow-overlay: 0 8px 24px rgb(31 35 40 / 12%);
  --mino-icon-folder: #dcb67a;
  --mino-icon-file: #6e6e6e;
  --mino-icon-html: #e36e6e;
  --mino-icon-md: #519aba;
}

@theme inline {
  --color-canvas: var(--mino-bg-canvas);
  --color-subtle: var(--mino-bg-subtle);
  --color-overlay: var(--mino-bg-overlay);
  --color-fg: var(--mino-fg);
  --color-strong: var(--mino-fg-strong);
  --color-muted: var(--mino-fg-muted);
  --color-faint: var(--mino-fg-subtle);
  --color-line: var(--mino-border);
  --color-split: var(--mino-border-muted);
  --color-accent: var(--mino-accent);
  --color-selected: var(--mino-bg-selected);
  --color-hover: var(--mino-bg-hover);
  --color-match: var(--mino-bg-match);
  --color-banner: var(--mino-banner-bg);
  --color-banner-fg: var(--mino-banner-fg);
  --color-banner-line: var(--mino-banner-border);
  --font-sans: var(--mino-font-sans);
  --font-mono: var(--mino-font-mono);
  --text-caption: var(--mino-text-caption);
  --text-ui: var(--mino-text-ui);
  --text-body: var(--mino-text-body);
  --text-prose: var(--mino-text-prose);
  --leading-prose: var(--mino-leading-prose);
  --radius-control: var(--mino-radius-control);
  --radius-icon: var(--mino-radius-icon);
  --shadow-overlay: var(--mino-shadow-overlay);
  --spacing-titlebar: var(--mino-height-titlebar);
  --spacing-activity: var(--mino-height-activity);
  --spacing-header: var(--mino-height-header);
  --spacing-control: var(--mino-height-control);
  --spacing-row: var(--mino-height-row);
  --spacing-row-lg: var(--mino-height-row-lg);
  --spacing-status: var(--mino-height-status);
  --spacing-sidebar: var(--mino-sidebar-width);
}

@layer components {
  .mino-icon-button {
    cursor: pointer;
  }

  .mino-icon-button:hover:not(:disabled):not([aria-disabled="true"]) {
    background-color: var(--mino-bg-hover);
  }

  .mino-icon-button:active:not(:disabled):not([aria-disabled="true"]) {
    background-color: var(--mino-bg-hover);
  }

  .mino-icon-button:focus-visible {
    outline: none;
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--mino-accent) 35%, transparent);
  }

  .mino-icon-button:disabled,
  .mino-icon-button[aria-disabled="true"] {
    cursor: not-allowed;
    color: var(--mino-fg-subtle);
  }

  .mino-icon-button:disabled:hover,
  .mino-icon-button[aria-disabled="true"]:hover {
    background-color: transparent;
  }

  .mino-list-row {
    cursor: pointer;
  }

  .mino-list-row:hover:not(:disabled):not([aria-disabled="true"]):not(.mino-selected) {
    background-color: var(--mino-bg-hover);
  }

  .mino-list-row:active:not(:disabled):not([aria-disabled="true"]):not(.mino-selected) {
    background-color: var(--mino-bg-hover);
  }

  .mino-list-row:focus-visible {
    outline: none;
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--mino-accent) 35%, transparent);
  }

  .mino-list-row:disabled,
  .mino-list-row[aria-disabled="true"] {
    cursor: not-allowed;
    color: var(--mino-fg-subtle);
  }

  .mino-list-row:disabled:hover,
  .mino-list-row[aria-disabled="true"]:hover {
    background-color: transparent;
  }

  .mino-list-row.mino-selected,
  .mino-list-row.mino-selected:hover,
  .mino-list-row.mino-selected:active {
    background-color: var(--mino-bg-selected);
    color: var(--mino-fg);
  }

  .mino-chrome-button {
    cursor: pointer;
  }

  .mino-chrome-button:hover:not(:disabled):not([aria-disabled="true"]) {
    border-color: var(--mino-accent);
  }

  .mino-chrome-button:active:not(:disabled):not([aria-disabled="true"]) {
    border-color: var(--mino-accent);
  }

  .mino-chrome-button:focus-visible {
    outline: none;
    border-color: var(--mino-accent);
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--mino-accent) 35%, transparent);
  }

  .mino-chrome-button:disabled,
  .mino-chrome-button[aria-disabled="true"] {
    cursor: not-allowed;
    color: var(--mino-fg-subtle);
  }

  .mino-status-chip {
    cursor: pointer;
  }

  .mino-status-chip:hover:not(:disabled):not([aria-disabled="true"]) {
    background-color: var(--mino-bg-hover);
  }

  .mino-status-chip:active:not(:disabled):not([aria-disabled="true"]) {
    background-color: var(--mino-bg-hover);
  }

  .mino-status-chip:focus-visible {
    outline: none;
    box-shadow: 0 0 0 1px color-mix(in srgb, var(--mino-accent) 35%, transparent);
  }

  .mino-status-chip:disabled,
  .mino-status-chip[aria-disabled="true"] {
    cursor: not-allowed;
    color: var(--mino-fg-subtle);
  }
}

iframe.preview-pending {
  visibility: hidden;
  opacity: 0;
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/styles/interactive-variants.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/styles/index.css web/src/styles/interactive-variants.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): define the semantic UI tokens

Replace the three old chrome variables with dark and light semantic tokens so later screens can stop hard-coding colors.
EOF
)"
```

---

### Task 2: Workbench shell

**Files:**
- Modify: `web/src/app/WorkbenchApp.tsx`
- Test: `web/src/app/WorkbenchApp.classes.test.ts`

**Interfaces:**
- Consumes: `h-titlebar`, `w-activity`, `h-activity`, `h-header`, `h-control`, `w-sidebar`, `bg-canvas`, `bg-subtle`, `text-fg`, `text-muted`, `text-strong`, `text-caption`, `text-ui`, `border-line`, `border-split`, `border-accent`, `bg-banner`, `text-banner-fg`, `border-banner-line`, `rounded-control`, `rounded-icon`, `font-sans`
- Produces: shell class names listed in the test below. Behavior of sidebar toggle, Quick Open, and preview open is unchanged.

- [ ] **Step 1: Write the failing source test**

Create `web/src/app/WorkbenchApp.classes.test.ts`:

```ts
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const source = readFileSync(new URL("./WorkbenchApp.tsx", import.meta.url), "utf8");

describe("WorkbenchApp classes", () => {
  it("uses token utilities for chrome size and color", () => {
    expect(source).toContain("h-titlebar");
    expect(source).toContain("w-activity");
    expect(source).toContain("h-activity");
    expect(source).toContain("h-header");
    expect(source).toContain("h-control");
    expect(source).toContain("bg-canvas");
    expect(source).toContain("bg-subtle");
    expect(source).toContain("border-split");
    expect(source).toContain("border-accent");
    expect(source).toContain("text-strong");
    expect(source).toContain("bg-banner");
    expect(source).toContain("text-banner-fg");
    expect(source).toContain("var(--mino-height-activity)");
    expect(source).toContain("var(--mino-sidebar-width)");
    expect(source).toContain('size={20}');
    expect(source).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    expect(source).not.toContain("data-theme");
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/app/WorkbenchApp.classes.test.ts`

Expected: FAIL because `h-titlebar` is absent and hex colors are present.

- [ ] **Step 3: Restyle the shell**

In `WorkbenchApp.tsx`, replace `gridCols` with:

```tsx
  const gridCols = sidebarCollapsed
    ? "grid-cols-[var(--mino-height-activity)_0px_1fr]"
    : "grid-cols-[var(--mino-height-activity)_min(var(--mino-sidebar-width),32vw)_1fr]";
```

Replace the outer page class with `flex min-h-screen min-w-[680px] flex-col bg-canvas font-sans text-fg`.

Replace the header class with `relative z-10 grid h-titlebar shrink-0 grid-cols-[1fr_auto_1fr] items-center gap-4 border-b border-split bg-canvas px-3`.

Replace the brand mark class with `grid size-4 place-items-center rounded-icon border border-line font-mono text-caption font-bold text-fg`.

Replace the Command Center class with `mino-chrome-button relative flex h-control w-full items-center justify-center overflow-hidden rounded-control border border-line bg-canvas px-6 text-center text-ui text-fg`.

Replace the search icon class with `text-muted`. Leave `size={14}`.

Replace the banner class with `border-b border-banner-line bg-banner px-3 py-1 text-center text-ui text-banner-fg`. Leave the text `Live reload unavailable — refresh manually`.

Replace the activity nav class with `flex w-activity flex-col border-r border-split bg-canvas`.

Replace the Explorer button class with:

```tsx
            className={`mino-icon-button grid h-activity w-activity place-items-center border-l-2 ${
              sidebarCollapsed
                ? "border-transparent text-muted"
                : "border-accent text-strong"
            }`}
```

Change that button’s `<Icon name="explorer" size={24} />` to `size={20}`.

Replace the aside class with:

```tsx
          className={`overflow-hidden border-r border-split bg-subtle ${
            sidebarCollapsed ? "invisible w-0 border-r-0 p-0" : "min-w-0"
          }`}
```

Replace the Explorer header class with `flex h-header items-center justify-between px-2 text-caption font-semibold uppercase tracking-[0.04em] text-muted`.

Replace each of the three header icon-button classes with `mino-icon-button grid size-6 place-items-center rounded-icon text-fg`.

Replace the header divider class with `mx-0.5 h-4 w-px bg-split`.

Replace the preview section class with `flex min-w-0 flex-col bg-canvas`.

Replace the breadcrumb bar class with `flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg`.

Replace the empty breadcrumb class with `text-muted`. Leave the text `No file selected`.

Replace the preview body wrapper class with `flex min-h-0 flex-1 flex-col bg-canvas`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/app/WorkbenchApp.classes.test.ts`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.classes.test.ts
git commit -m "$(cat <<'EOF'
feat(web): restyle the workbench shell with tokens

Tighten the title bar, activity bar, and sidebar chrome without changing how files open.
EOF
)"
```

---

### Task 3: Explorer rows

**Files:**
- Modify: `web/src/features/explorer/ExplorerTree.tsx`
- Test: `web/src/features/explorer/ExplorerTree.test.tsx`

**Interfaces:**
- Consumes: `h-row`, `text-body`, `text-fg`, `text-muted`, `bg-split`
- Produces: file and folder rows at `h-row`; tree-line segments use `bg-split`. Indent math `8 + depth * 16` stays.

- [ ] **Step 1: Add the failing assertion**

Add this test to `describe` in `ExplorerTree.test.tsx`:

```tsx
  it("renders token row height and split-colored tree lines", () => {
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath="docs/sample.md"
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const file = view.getByRole("button", { name: "hello.html" });
    expect(file.className).toContain("h-row");
    expect(file.className).toContain("text-body");
    expect(file.className).toContain("text-fg");
    const line = view.container.querySelector(".mino-tree-lines span");
    expect(line).toBeTruthy();
    expect(line!.className).toContain("bg-split");
    expect(file.className).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
  });
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/features/explorer/ExplorerTree.test.tsx`

Expected: FAIL because `h-row` is absent.

- [ ] **Step 3: Restyle the rows**

Replace every `bg-[#373737]` on tree-line spans with `bg-split`.

Replace the file button class with:

```tsx
          className={`mino-list-row relative flex h-row w-full items-center gap-1 pr-2 text-left text-body text-fg ${
            selected ? "mino-selected" : ""
          }`}
```

Replace the folder button class with `mino-list-row relative flex h-row w-full items-center gap-1 pr-2 text-left text-body text-fg`.

Replace both status paragraphs’ classes with `px-3 py-2 text-body text-muted`. Leave both strings: `statusMessage` and `No HTML or Markdown files found.`

Do not change `const pad = 8 + depth * 16` or the `left` / `top` pixel math in `TreeLines`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/features/explorer/ExplorerTree.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/features/explorer/ExplorerTree.tsx web/src/features/explorer/ExplorerTree.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): restyle explorer rows with tokens

Use the shared row height and border color while keeping the existing tree-line geometry.
EOF
)"
```

---

### Task 4: Quick Open

**Files:**
- Modify: `web/src/features/quick-open/QuickOpen.tsx`
- Test: `web/src/features/quick-open/QuickOpen.test.tsx`

**Interfaces:**
- Consumes: `bg-overlay`, `border-line`, `border-split`, `rounded-control`, `shadow-overlay`, `h-row-lg`, `text-body`, `text-ui`, `text-fg`, `text-muted`, `bg-match`, `h-titlebar`
- Produces: dialog classes and `bg-match` on `<mark>`. Empty strings stay `Type to search files` and `No matching files.`

- [ ] **Step 1: Add the failing test**

Add this test to `describe("QuickOpen")`:

```tsx
  it("uses overlay tokens and a match wash", async () => {
    const user = userEvent.setup();
    const view = render(
      <QuickOpen
        open
        fileIndex={fileIndex}
        recents={[]}
        onClose={() => {}}
        onOpen={() => {}}
      />,
    );
    const dialog = view.getByRole("dialog", { name: "Quick Open" });
    expect(dialog.className).toContain("bg-overlay");
    expect(dialog.className).toContain("rounded-control");
    expect(dialog.className).toContain("shadow-overlay");
    expect(dialog.className).toContain("top-[var(--mino-height-titlebar)]");
    await user.type(view.getByRole("combobox"), "sample");
    const mark = view.container.querySelector("mark");
    expect(mark).toBeTruthy();
    expect(mark!.className).toContain("bg-match");
    expect(mark!.className).toContain("text-inherit");
  });
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/features/quick-open/QuickOpen.test.tsx`

Expected: FAIL because `bg-overlay` is absent.

- [ ] **Step 3: Restyle Quick Open**

Replace the scrim class with `fixed inset-0 z-40 bg-[var(--mino-scrim)]`.

Replace the dialog class with `fixed left-1/2 top-[var(--mino-height-titlebar)] z-50 w-[min(600px,70vw)] -translate-x-1/2 overflow-hidden rounded-control border border-line bg-overlay shadow-overlay`.

Replace the label class with `flex h-titlebar items-center gap-2 border-b border-split px-3`.

Replace the search icon class with `text-muted`.

Replace the input class with `min-w-0 flex-1 bg-transparent text-body text-fg outline-none placeholder:text-muted`.

Replace the empty-row class with `px-3 py-2 text-body text-muted`.

Replace the option button class with:

```tsx
                    className={`mino-list-row flex h-row-lg w-full items-center gap-2 px-3 text-left text-body text-fg ${
                      isActive ? "mino-selected" : ""
                    }`}
```

Replace the parent-path class with `ml-auto min-w-0 truncate text-ui text-muted`.

Replace the `<mark>` class with `rounded-sm bg-match text-inherit`.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/features/quick-open/QuickOpen.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/features/quick-open/QuickOpen.tsx web/src/features/quick-open/QuickOpen.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): restyle Quick Open with tokens

Sit the dialog on the shorter title bar and mark matches with the accent wash.
EOF
)"
```

---

### Task 5: Status bar and empty preview

**Files:**
- Modify: `web/src/features/status-bar/StatusBar.tsx`
- Modify: `web/src/features/status-bar/StatusBar.test.tsx`
- Modify: `web/src/features/preview/PreviewPane.tsx`
- Test: `web/src/features/preview/PreviewPane.test.tsx`

**Interfaces:**
- Consumes: `h-status`, `h-row`, `bg-canvas`, `bg-overlay`, `text-fg`, `text-muted`, `text-body`, `text-ui`, `border-split`, `rounded-control`, `shadow-overlay`
- Produces: footer and menu classes asserted below. Width labels stay `标宽` / `较宽` / `全宽`. The iframe keeps `bg-white`.

- [ ] **Step 1: Update the failing assertions**

In `StatusBar.test.tsx`, replace the body of `uses Dark Modern shell colors and forbids Default Dark+ blue` with:

```tsx
    const footer = view.container.querySelector("footer");
    expect(footer).toBeTruthy();
    const cls = footer!.className;
    expect(cls).toContain("bg-canvas");
    expect(cls).toContain("text-fg");
    expect(cls).toContain("border-t");
    expect(cls).toContain("border-split");
    expect(cls).toContain("h-status");
    expect(cls.toLowerCase()).not.toContain("007acc");
    expect(cls).not.toContain("text-white");

    const trigger = within(view.container).getByRole("button", { name: "较宽" });
    expect(trigger.className).toContain("mino-status-chip");
    expect(trigger.className).not.toContain("hover:bg-white/15");

    await user.click(trigger);
    const menu = within(view.container).getByRole("menu");
    expect(menu.className).toContain("bg-overlay");
    expect(menu.className).toContain("text-fg");
    expect(menu.className).toContain("rounded-control");
    expect(menu.className).toContain("shadow-overlay");
    const item = within(view.container).getByRole("menuitemradio", { name: "标宽" });
    expect(item.className).toContain("mino-list-row");
    expect(item.className).toContain("h-row");
    expect(item.className).not.toContain("hover:bg-[#2a2d2e]");
```

In the test `hides width control for non-markdown but keeps the 22px bar`, replace `h-[22px]` with `h-status`.

In `PreviewPane.test.tsx`, extend `shows empty state when path is empty`:

```tsx
    const title = view.getByText("No preview selected");
    expect(title.className).toContain("text-fg");
    expect(view.getByText("Choose an HTML or Markdown file from the sidebar.").className).toContain(
      "text-body",
    );
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd web && npm test -- src/features/status-bar/StatusBar.test.tsx src/features/preview/PreviewPane.test.tsx`

Expected: FAIL because `bg-canvas` and `text-fg` are absent.

- [ ] **Step 3: Restyle the bar and the empty state**

Replace the StatusBar footer class with `flex h-status shrink-0 items-center justify-end gap-2 border-t border-split bg-canvas px-2 text-ui text-fg`.

Replace the menu class with `absolute bottom-full right-0 mb-1 min-w-[88px] rounded-control border border-split bg-overlay py-1 text-fg shadow-overlay`.

Replace the menu item class expression with:

```tsx
                        "mino-list-row block h-row w-full text-left text-body " +
                        (checked ? "relative pl-7 pr-3" : "px-3")
```

Replace the check-mark class with `absolute left-2 top-1/2 -translate-y-1/2 text-caption text-fg`.

In `PreviewPane.tsx`, replace the empty wrapper class with `flex flex-1 flex-col items-center justify-center gap-2 p-8 text-center text-muted`.

Replace the strong class with `text-fg`.

Replace the span class with `max-w-sm text-body`.

Leave the iframe class as `h-full w-full flex-1 border-0 bg-white ${pendingClass}`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npm test -- src/features/status-bar/StatusBar.test.tsx src/features/preview/PreviewPane.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/features/status-bar/StatusBar.tsx web/src/features/status-bar/StatusBar.test.tsx web/src/features/preview/PreviewPane.tsx web/src/features/preview/PreviewPane.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): restyle the status bar and empty preview

Point the width menu and empty copy at tokens, and leave the preview iframe white.
EOF
)"
```

---

### Task 6: Markdown viewer

**Files:**
- Modify: `web/src/md/viewer.css`
- Test: `web/src/md/viewer-tokens.test.ts`

**Interfaces:**
- Consumes: every `--mino-*` token from Task 1. Does not use Tailwind utilities; this file is plain CSS.
- Produces: prose at `--mino-text-prose` / `--mino-leading-prose`, heading sizes 32 / 24 / 20 / 16, and no hex, `rgb(`, or `hsl(` in the file. Width rules (`960px`, `1400px`, `1644px`, `1204px`) stay.

- [ ] **Step 1: Write the failing test**

Create `web/src/md/viewer-tokens.test.ts`:

```ts
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./viewer.css", import.meta.url), "utf8");

describe("viewer tokens", () => {
  it("uses semantic tokens and the prose scale", () => {
    expect(css).toContain("font-size: var(--mino-text-prose)");
    expect(css).toContain("line-height: var(--mino-leading-prose)");
    expect(css).toContain("font-size: 32px");
    expect(css).toContain("font-size: 24px");
    expect(css).toContain("font-size: 20px");
    expect(css).toContain("font-size: 16px");
    expect(css).toContain("var(--mino-bg-subtle)");
    expect(css).toContain("var(--mino-accent)");
    expect(css).toContain("var(--mino-scrim-strong)");
    expect(css).toContain("var(--mino-banner-bg)");
    expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    expect(css).not.toContain("rgb(");
    expect(css).not.toContain("hsl(");
    expect(css).toContain("padding: 24px 32px 56px");
    expect(css).toContain("max-width: 960px");
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/md/viewer-tokens.test.ts`

Expected: FAIL because `font-size: 15px` is still there and hex colors remain.

- [ ] **Step 3: Replace color and type declarations**

Apply these replacements in `web/src/md/viewer.css`. Leave every `max-width`, `@media`, and Mermaid camera rule that is not listed here unchanged.

`body`:

```css
body {
  margin: 0;
  background: var(--mino-bg-canvas);
  color: var(--mino-fg);
  font-family: var(--mino-font-sans);
  font-size: var(--mino-text-prose);
  line-height: var(--mino-leading-prose);
}
```

In the first `.markdown-body` rule, replace `font-size: 15px;` with:

```css
  font-size: var(--mino-text-prose);
  line-height: var(--mino-leading-prose);
```

Keep `padding: 24px 32px 56px`.

Replace the shared heading rule and the h1/h2 border rule with:

```css
.markdown-body h1,
.markdown-body h2,
.markdown-body h3,
.markdown-body h4,
.markdown-body h5,
.markdown-body h6 {
  color: var(--mino-fg);
  font-weight: 600;
  line-height: 1.25;
}

.markdown-body h1 {
  font-size: 32px;
  margin: var(--mino-space-5) 0 var(--mino-space-4);
  padding-bottom: var(--mino-space-2);
  border-bottom: 1px solid var(--mino-border-muted);
}

.markdown-body h2 {
  font-size: 24px;
  margin: var(--mino-space-5) 0 var(--mino-space-4);
  padding-bottom: var(--mino-space-2);
  border-bottom: 1px solid var(--mino-border-muted);
}

.markdown-body h3 {
  font-size: 20px;
  margin: var(--mino-space-5) 0 var(--mino-space-2);
}

.markdown-body h4,
.markdown-body h5,
.markdown-body h6 {
  font-size: 16px;
  margin: var(--mino-space-5) 0 var(--mino-space-2);
}
```

Replace the block margin `margin: 0 0 1em;` with `margin: 0 0 var(--mino-space-4);`.

Replace link rules with:

```css
.markdown-body a {
  color: var(--mino-accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.markdown-body a:hover {
  color: var(--mino-accent);
}

.markdown-body a:focus-visible {
  outline: none;
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--mino-accent) 35%, transparent);
}
```

Replace the blockquote color and border with `color: var(--mino-fg-muted);` and `border-left: 4px solid var(--mino-border-muted);`. Set its left padding to `var(--mino-space-4)`.

Replace the `hr` background with `background: var(--mino-border-muted);`.

Replace table cell borders with `border: 1px solid var(--mino-border-muted);`.

Replace the `th` color and background with `color: var(--mino-fg);` and `background: var(--mino-bg-subtle);`.

Replace the zebra background with `background: var(--mino-bg-hover);`.

Replace inline `code` color, background, radius, family, and size with:

```css
  color: var(--mino-fg);
  background: var(--mino-bg-subtle);
  border-radius: var(--mino-radius-icon);
  font-family: var(--mino-font-mono);
  font-size: 0.85em;
```

Replace `pre` background, border, radius, and padding with:

```css
  padding: var(--mino-space-4);
  background: var(--mino-bg-subtle);
  border: 1px solid var(--mino-border-muted);
  border-radius: var(--mino-radius-control);
```

Replace `pre code`’s `font-size: 13px;` with `font-size: var(--mino-text-body);`.

Replace `.mermaid-block` border, radius, and background with:

```css
  border: 1px solid var(--mino-border-muted);
  border-radius: var(--mino-radius-control);
  background: var(--mino-bg-subtle);
```

Replace `.mermaid-toolbar` border and background with `border-bottom: 1px solid var(--mino-border-muted);` and `background: var(--mino-bg-canvas);`. Set padding to `var(--mino-space-1) var(--mino-space-2)`.

Replace `.mermaid-toolbar button` border, color, radius, and font-size with:

```css
  border: 1px solid var(--mino-border);
  color: var(--mino-fg);
  border-radius: var(--mino-radius-icon);
  font-size: var(--mino-text-ui);
```

Replace the pressed-button border and color with `border-color: var(--mino-accent);` and `color: var(--mino-fg);`.

Replace `.mermaid-block pre.mermaid-source` background with `background: var(--mino-bg-subtle);` and its font-family with `var(--mino-font-mono)`.

Replace `.mermaid-viewport` background with `background: var(--mino-bg-subtle);`.

Replace `.mermaid-fs-overlay` background with `background: var(--mino-scrim-strong);`.

Replace `.mermaid-fs-chrome button` background, border, color, and radius with:

```css
  background: var(--mino-bg-canvas);
  border: 1px solid var(--mino-border);
  color: var(--mino-fg);
  border-radius: var(--mino-radius-icon);
```

Replace `.mermaid-fs-stage` background, border, and radius with:

```css
  background: var(--mino-bg-canvas);
  border: 1px solid var(--mino-border-muted);
  border-radius: var(--mino-radius-control);
```

Replace `.error, .render-error` color, background, border, and radius with:

```css
  color: var(--mino-banner-fg);
  background: var(--mino-banner-bg);
  border: 1px solid var(--mino-banner-border);
  border-radius: var(--mino-radius-icon);
```

Replace `.toc` color and font-size with `color: var(--mino-fg-muted);` and `font-size: var(--mino-text-ui);`.

Replace `.toc-title` color and font-size with `color: var(--mino-fg-muted);` and `font-size: var(--mino-text-caption);`.

Replace `.toc-toggle` border, color, radius, and font-size with:

```css
  border: 1px solid var(--mino-border);
  color: var(--mino-fg-muted);
  border-radius: var(--mino-radius-icon);
  font-size: var(--mino-text-caption);
```

Replace `.toc-link` color with `color: var(--mino-fg-muted);`.

Replace `.toc-link:hover` and `.toc-link.active` color with `color: var(--mino-fg);`.

Replace `.toc-link.active`’s border color with `border-left-color: var(--mino-accent);`.

Do not change `.mino-list-row.toc-link.active:hover` (`background-color: transparent`). Do not change Mermaid `grab` / `grabbing` rules.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/md/viewer-tokens.test.ts src/md/MarkdownViewer.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/md/viewer.css web/src/md/viewer-tokens.test.ts
git commit -m "$(cat <<'EOF'
feat(web): restyle the markdown viewer with tokens

Raise prose to 16px and point outline, code, and Mermaid chrome at the shared palette.
EOF
)"
```

---

### Task 7: File icon fills

**Files:**
- Modify: `web/src/components/Icon.tsx`
- Test: `web/src/components/Icon.test.ts`

**Interfaces:**
- Consumes: `--mino-icon-folder`, `--mino-icon-file`, `--mino-icon-html`, `--mino-icon-md`
- Produces: `ICON_FILLS` values that are those variables. `fileIconName` is unchanged.

- [ ] **Step 1: Write the failing test**

Create `web/src/components/Icon.test.ts`:

```ts
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const source = readFileSync(new URL("./Icon.tsx", import.meta.url), "utf8");

describe("Icon fills", () => {
  it("reads file-type color from tokens", () => {
    expect(source).toContain('folder: "var(--mino-icon-folder)"');
    expect(source).toContain('"folder-open": "var(--mino-icon-folder)"');
    expect(source).toContain('file: "var(--mino-icon-file)"');
    expect(source).toContain('"file-html": "var(--mino-icon-html)"');
    expect(source).toContain('"file-md": "var(--mino-icon-md)"');
    expect(source).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npm test -- src/components/Icon.test.ts`

Expected: FAIL because fills are still `#dcb67a`, `#6e6e6e`, `#e36e6e`, and `#519aba`.

- [ ] **Step 3: Point fills at the tokens**

Replace `ICON_FILLS` with:

```ts
const ICON_FILLS: Record<string, string> = {
  folder: "var(--mino-icon-folder)",
  "folder-open": "var(--mino-icon-folder)",
  file: "var(--mino-icon-file)",
  "file-html": "var(--mino-icon-html)",
  "file-md": "var(--mino-icon-md)",
};
```

Leave `fill={fill}` as it is. `currentColor` remains the fallback for icons that are not in this map.

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npm test -- src/components/Icon.test.ts`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/components/Icon.tsx web/src/components/Icon.test.ts
git commit -m "$(cat <<'EOF'
feat(web): move file icon colors onto tokens

Keep the current folder, HTML, and Markdown hues, but stop hard-coding them in the component.
EOF
)"
```

---

### Task 8: Raw-color guard

**Files:**
- Create: `web/src/styles/no-raw-color.test.ts`

**Interfaces:**
- Consumes: the files restyled in Tasks 1–7
- Produces: a test that fails the suite if a later change adds a hex, `rgb(`, or `hsl(` literal outside the two token blocks, or sets `data-theme`.

- [ ] **Step 1: Write the guard**

Create `web/src/styles/no-raw-color.test.ts`:

```ts
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";

const srcRoot = join(import.meta.dirname, "..");
const literal = /#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/;

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return walk(path);
    return path;
  });
}

function sourceFiles() {
  return walk(srcRoot).filter(
    (path) => /\.(tsx|ts|css)$/.test(path) && !/\.test\.(tsx|ts)$/.test(path),
  );
}

describe("raw colors", () => {
  it("keeps color literals inside the token blocks", () => {
    const offenders: string[] = [];
    for (const path of sourceFiles()) {
      let text = readFileSync(path, "utf8");
      if (path.endsWith(`${join("styles", "index.css")}`)) {
        text = text
          .replace(/:root\s*\{[^}]*\}/, "")
          .replace(/\[data-theme="light"\]\s*\{[^}]*\}/, "");
      }
      if (literal.test(text)) offenders.push(relative(srcRoot, path));
    }
    expect(offenders).toEqual([]);
  });

  it("does not set data-theme", () => {
    const setters = sourceFiles().filter((path) =>
      /data-theme\s*=/.test(readFileSync(path, "utf8")),
    );
    expect(setters).toEqual([]);
  });
});
```

`import.meta.dirname` is available under the web package’s Node 20+ target. If Vitest reports it missing, replace that line with `dirname(fileURLToPath(import.meta.url))` and add the `node:path` / `node:url` imports. Do not weaken the regex.

- [ ] **Step 2: Run the guard**

Run: `cd web && npm test -- src/styles/no-raw-color.test.ts`

Expected: PASS. If it fails, the assertion prints the relative path. Replace that file’s literal with the token from Task 1, then re-run. Do not add the file to an allowlist.

- [ ] **Step 3: Run the whole web suite**

Run: `cd web && npm test`

Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add web/src/styles/no-raw-color.test.ts
git commit -m "$(cat <<'EOF'
test(web): reject raw colors outside the UI tokens

Fail the suite when a component or the viewer stylesheet hard-codes a color again.
EOF
)"
```

---

### Task 9: Rebuild the embedded UI

**Files:**
- Modify: `internal/ui/dist/**` (generated)
- Modify: `internal/ui/viewer_template.html` (generated)

**Interfaces:**
- Consumes: the source from Tasks 1–8
- Produces: an embed whose CSS contains `--mino-bg-canvas: #0d1117`. No Go code changes.

- [ ] **Step 1: Build**

Run: `cd web && npm run build`

Expected: exit 0. The script typechecks, writes `internal/ui/dist`, and regenerates `internal/ui/viewer_template.html`.

- [ ] **Step 2: Confirm the token survived the bundle**

Run: `rg -n "mino-bg-canvas" internal/ui/dist internal/ui/viewer_template.html`

Expected: at least one match for `--mino-bg-canvas` or `mino-bg-canvas` in a generated CSS asset. The viewer template does not need to inline the token if the built CSS asset does.

- [ ] **Step 3: Commit only the generated UI**

```bash
git add internal/ui/dist internal/ui/viewer_template.html
git commit -m "$(cat <<'EOF'
chore(ui): rebuild the embed after the token restyle

Publish the tighter dark shell in the assets the Go binary embeds.
EOF
)"
```

Do not stage unrelated files.

- [ ] **Step 4: Manual smoke**

From the repo root, with the new embed:

```bash
go run ./cmd/mino ./example --port 52341
```

Open `http://127.0.0.1:52341/` and check:

1. Title bar is shorter than before, activity bar is narrow, Explorer rows are one line, status bar is still a single thin row.
2. Open `hello.html`. The iframe shows the page, not a dark document background.
3. Ctrl/Cmd+P, type `timer`, Enter opens `tools/timer.html`.
4. Open `docs/sample.md`. Outline is on a wide window. Status-bar width choices still change the column. Body text is larger than the file tree.
5. Refresh the tab. The same file is still open.
6. Stop the server, or otherwise force the watch banner. The banner still reads `Live reload unavailable — refresh manually`.
