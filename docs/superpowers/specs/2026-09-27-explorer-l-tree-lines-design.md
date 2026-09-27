# Explorer Tree: Remove Twistie, L-Shaped Guides Under Icons

**Date:** 2026-09-27  
**Status:** Approved for planning  
**Scope:** Left Explorer file tree — remove chevron twisties; draw classic L-shaped hierarchy lines aligned under folder icons  
**Approach:** Per-row CSS tree lines with sibling “last child” flags (no SVG overlay, no whole-tree canvas)

## Problem

The Explorer currently shows a chevron to the left of every folder and paints vertical indent guides in the gutter left of that twistie. The requested look is closer to a classic file tree: no arrows, and connectors that drop from under folder icons and L-join into child rows, with last-sibling verticals truncated.

## Goals

1. Remove the left-side chevron (and the matching 16px spacer on file rows).
2. Keep whole-row click behavior: folder toggles expand/collapse; file opens preview.
3. Draw L-shaped tree lines in `#373737`, originating under folder icons (not through icons), with last-sibling truncation.
4. Preserve Expand All / Collapse All, selection highlight, Quick Open reveal, and existing density tokens.

## Non-Goals

- Keyboard navigation, context menus, virtualization
- Persisting expand state
- Header / Expand All / Collapse All / backend `/api/tree` changes
- Pixel-perfect visual regression tests
- Deleting the unused `chevron` icon asset (optional cleanup later)

## Approach (chosen)

**Per-row CSS guides with ancestor last-flags**, replacing `IndentGuides` inside `ExplorerTree.tsx`.

Rejected alternatives:

- Whole-tree SVG overlay — cleaner curves, but needs layout measurement on scroll/expand.
- Keep continuous indent guides + add horizontal stubs — fights last-sibling truncation and looks half-migrated.

## Visual

Tokens (unchanged from prior Explorer work):

| Token | Hex | Role |
|-------|-----|------|
| sidebar | `#1f1f1f` | Explorer background |
| text | `#cccccc` | Names |
| hover | `#2a2d2e` | Row hover |
| selection | `#04395e` | Open **file** row only |
| guide | `#373737` | Tree lines |
| muted | `#6e6e6e` | Empty/status copy |

Type: tree rows stay 13px / 22px line-height.

Row geometry:

- `paddingLeft = 8 + depth * 16`
- Content: `[16px icon][gap][name]` — no twistie column
- Icon center at depth `d`: `x = 8 + d * 16 + 8` (= `16 + d * 16`)
- Expanded folders use `folder-open`; collapsed use `folder`

Tree line rules (paint on a row at depth `d`; column `i` is centered at `x = 16 + i * 16`):

1. **Strict ancestor verticals (`i` in `0 .. d-2`):** If `!ancestorLastFlags[i]`, draw a full-height 1px vertical on column `i`. If the ancestor was last among its siblings, draw nothing on that column (truncation carries down the tree).
2. **Parent-column L (`d > 0`, column `i = d-1`):** Always draw vertical from the top of the row to mid-row (~11px) and a horizontal (~8px) to the left edge of this row’s icon. If `!isLast`, also draw vertical from mid-row to the bottom of the row (continues to the next sibling). If `isLast`, stop at mid-row (classic last-child truncation). Do **not** use `ancestorLastFlags[d-1]` for this downward continuation — that flag describes the parent’s own lastness among *its* siblings, not whether *this* row has a following sibling.
3. **Folder stub:** If the row is a directory, expanded, and has at least one child, draw a short vertical from the bottom of the folder icon downward within the row (stub that visually “grows” into the first child’s connector). Collapsed or empty dirs draw no stub.
4. Guides are `pointer-events: none` and must not block row clicks. They remain visible over the selected-file background.

Depth 0 rows have no L connector; they only show a stub when expanded with children.

## Interaction

| Action | Result |
|--------|--------|
| Click folder row (icon or name) | Toggle expand for that path (unchanged) |
| Click file row | Open path (unchanged) |
| Expand all / Collapse all | Unchanged header behavior |
| Open file / Quick Open / restore | Still expands ancestors (unchanged) |

No new keyboard affordance replaces the chevron; whole-row click is the expand control.

## Architecture

State owner remains `WorkbenchApp`. `ExplorerTree` stays presentational.

```text
WorkbenchApp
  expandedPaths, selectedPath, handlers
       └─ ExplorerTree
            └─ TreeRow (isLast, ancestorLastFlags, depth)
                 ├─ TreeLines (CSS absolute spans)
                 ├─ Icon (folder / folder-open / file)
                 └─ name
```

| File | Change |
|------|--------|
| `web/src/features/explorer/ExplorerTree.tsx` | Remove chevron/spacer; replace `IndentGuides` with L-line rendering; pass `isLast` + `ancestorLastFlags` |
| `web/src/features/explorer/ExplorerTree.test.tsx` | Update indentation/structure expectations; assert no chevron; keep click/collapse/selection coverage |

`ExplorerTree` public props unchanged: `root`, `expandedPaths`, `selectedPath`, `onToggleExpand`, `onOpenPath`, `statusMessage`.

Internal `TreeRow` additions:

- `isLast: boolean` — whether this node is the last child of its parent
- `ancestorLastFlags: boolean[]` — for each ancestor depth, whether that ancestor was last among its siblings

When mapping children at index `i` of `n`:

- `isLast = i === n - 1`
- child `ancestorLastFlags = [...ancestorLastFlags, isLast]` (parent appends its own `isLast` for descendants)

Root `root.children` start with `ancestorLastFlags = []` and depth `0`.

## Error and edge cases

| Situation | Behavior |
|-----------|----------|
| Loading / load failure / empty tree | Existing status copy only; no rows, no lines |
| Top-level files only | No L connectors, no stubs |
| Empty directory from API | Clickable expand; no stub; no children |
| Collapse all then expand one folder | Children appear with correct L lines |
| Chain of last-only children | No continuing verticals on those ancestor columns |
| Selected file row | Selection fill unchanged; lines still visible |

## Testing

1. **Keep:** file click → `onOpenPath`; folder click → `onToggleExpand`; children hidden when collapsed; selected file uses selection class; folders are not selected.
2. **Update:** nested indent still uses 16px columns via `paddingLeft` (`8 + depth * 16`).
3. **Add (light):** folder rows do not render the chevron icon; tree-line container present on nested rows (`aria-hidden` guides).
4. **Out of scope:** exact pixel positions of L segments; full `WorkbenchApp` mount; new Go tests.

## Success criteria

1. No left chevron on folder rows; file rows have no twistie spacer.
2. Nested rows show L connectors aligned to parent icon centers; last siblings truncate the downward vertical.
3. Expanded non-empty folders show a stub under the icon; collapsed/empty do not.
4. Expand All / Collapse All, open-file selection, and ancestor expansion on open behave as today.

## Implementation notes

- Prefer absolute-positioned 1px spans (same technique as current guides); no canvas or layout library.
- Do not change color tokens or row type metrics.
- English UI strings elsewhere unchanged; this change adds no new copy.
- YAGNI: do not refactor `WorkbenchApp` or extract a shared tree-line package.
