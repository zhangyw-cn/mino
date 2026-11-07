import { cleanup, render, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TreeNode } from "../../lib/api";
import { ExplorerTree } from "./ExplorerTree";

const root: TreeNode = {
  name: "",
  path: "",
  type: "dir",
  children: [
    {
      name: "docs",
      path: "docs",
      type: "dir",
      children: [
        { name: "sample.md", path: "docs/sample.md", type: "file", children: [] },
      ],
    },
    { name: "hello.html", path: "hello.html", type: "file", children: [] },
  ],
};

const siblingsRoot: TreeNode = {
  name: "",
  path: "",
  type: "dir",
  children: [
    {
      name: "docs",
      path: "docs",
      type: "dir",
      children: [
        { name: "a.md", path: "docs/a.md", type: "file", children: [] },
        { name: "b.md", path: "docs/b.md", type: "file", children: [] },
      ],
    },
  ],
};

const lastOnlyChainRoot: TreeNode = {
  name: "",
  path: "",
  type: "dir",
  children: [
    {
      name: "only",
      path: "only",
      type: "dir",
      children: [
        {
          name: "nested",
          path: "only/nested",
          type: "dir",
          children: [
            { name: "leaf.md", path: "only/nested/leaf.md", type: "file", children: [] },
          ],
        },
      ],
    },
  ],
};

function treeLines(row: HTMLElement): HTMLElement | null {
  return row.querySelector(".mino-tree-lines");
}

function guideSpans(row: HTMLElement): HTMLElement[] {
  const lines = treeLines(row);
  if (!lines) return [];
  return Array.from(lines.querySelectorAll(":scope > span"));
}

function hasParentBottomContinuation(row: HTMLElement, parentColX: number): boolean {
  return guideSpans(row).some(
    (span) =>
      span.style.left === `${parentColX}px` &&
      span.style.top === "11px" &&
      span.style.bottom === "0px" &&
      span.className.includes("w-px"),
  );
}

function hasFolderStub(row: HTMLElement, colX: number): boolean {
  return guideSpans(row).some(
    (span) =>
      span.style.left === `${colX}px` &&
      span.style.top === "19px" &&
      span.style.bottom === "0px" &&
      span.className.includes("w-px"),
  );
}

function hasFullAncestorVertical(row: HTMLElement, colX: number): boolean {
  return guideSpans(row).some(
    (span) =>
      span.style.left === `${colX}px` &&
      span.className.includes("inset-y-0") &&
      span.className.includes("w-px"),
  );
}

afterEach(() => cleanup());

describe("ExplorerTree", () => {
  it("opens file on click", async () => {
    const user = userEvent.setup();
    const onOpenPath = vi.fn();
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={onOpenPath}
      />,
    );
    const fileBtn = within(view.container).getByRole("button", { name: "hello.html" });
    expect(fileBtn.className).toContain("mino-list-row");
    await user.click(fileBtn);
    expect(onOpenPath).toHaveBeenCalledWith("hello.html");
  });

  it("toggles directory expand", async () => {
    const user = userEvent.setup();
    const onToggleExpand = vi.fn();
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set([""])}
        selectedPath=""
        onToggleExpand={onToggleExpand}
        onOpenPath={() => {}}
      />,
    );
    await user.click(
      within(view.container).getByRole("button", { name: "docs", expanded: false }),
    );
    expect(onToggleExpand).toHaveBeenCalledWith("docs", true);
  });

  it("indents nested rows by 16px columns", () => {
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const top = within(view.container).getByRole("button", { name: "docs" });
    const nested = within(view.container).getByRole("button", { name: "sample.md" });
    expect(top.style.paddingLeft).toBe("8px");
    expect(nested.style.paddingLeft).toBe("24px");
  });

  it("does not render a chevron twistie on folder rows", () => {
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const folder = within(view.container).getByRole("button", { name: "docs" });
    expect(folder.querySelectorAll("svg")).toHaveLength(1);
    expect(folder.innerHTML).not.toContain("M6 4v8l6-4z");
    expect(view.container.textContent).not.toContain("▶");
  });

  it("draws aria-hidden tree lines on nested rows but not on depth-0 files", () => {
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const nested = within(view.container).getByRole("button", { name: "sample.md" });
    const lines = treeLines(nested);
    expect(lines).not.toBeNull();
    expect(lines!.getAttribute("aria-hidden")).toBe("true");
    const topFile = within(view.container).getByRole("button", { name: "hello.html" });
    expect(treeLines(topFile)).toBeNull();
    expect(topFile.style.paddingLeft).toBe("8px");
  });

  it("continues the parent vertical for non-last siblings and truncates for last", () => {
    const view = render(
      <ExplorerTree
        root={siblingsRoot}
        expandedPaths={new Set(["", "docs"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const first = within(view.container).getByRole("button", { name: "a.md" });
    const last = within(view.container).getByRole("button", { name: "b.md" });
    expect(hasParentBottomContinuation(first, 16)).toBe(true);
    expect(hasParentBottomContinuation(last, 16)).toBe(false);
  });

  it("draws a folder stub under expanded non-empty folders only", () => {
    const expanded = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const openFolder = within(expanded.container).getByRole("button", { name: "docs" });
    expect(hasFolderStub(openFolder, 16)).toBe(true);
    cleanup();

    const collapsed = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set([""])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const closedFolder = within(collapsed.container).getByRole("button", { name: "docs" });
    expect(treeLines(closedFolder)).toBeNull();
  });

  it("omits ancestor verticals when an ancestor was the last sibling", () => {
    const view = render(
      <ExplorerTree
        root={lastOnlyChainRoot}
        expandedPaths={new Set(["", "only", "only/nested"])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const leaf = within(view.container).getByRole("button", { name: "leaf.md" });
    expect(treeLines(leaf)).not.toBeNull();
    expect(hasFullAncestorVertical(leaf, 16)).toBe(false);
  });

  it("does not render children when a folder is collapsed", () => {
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set([""])}
        selectedPath=""
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    expect(within(view.container).queryByRole("button", { name: "sample.md" })).toBeNull();
  });

  it("highlights the selected file", () => {
    const view = render(
      <ExplorerTree
        root={root}
        expandedPaths={new Set(["", "docs"])}
        selectedPath="docs/sample.md"
        onToggleExpand={() => {}}
        onOpenPath={() => {}}
      />,
    );
    const selected = within(view.container).getByRole("button", { name: "sample.md" });
    expect(selected.className).toContain("mino-list-row");
    expect(selected.className).toContain("mino-selected");
    const other = within(view.container).getByRole("button", { name: "hello.html" });
    expect(other.className).toContain("mino-list-row");
    expect(other.className).not.toContain("mino-selected");
    const folder = within(view.container).getByRole("button", { name: "docs" });
    expect(folder.className).toContain("mino-list-row");
    expect(folder.className).not.toContain("mino-selected");
  });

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
});
