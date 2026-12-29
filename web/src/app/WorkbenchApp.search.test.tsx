import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { WorkbenchApp } from "./WorkbenchApp";

const tree = {
  name: "",
  path: "",
  type: "dir",
  children: [{ name: "a.md", path: "a.md", type: "file" }],
};

const config = {
  name: "notes",
  port: 0,
  host: "127.0.0.1",
  ignore: [],
  previewWidth: "wide",
  fulltextIndex: false,
  fulltextMaxFileBytes: 4194304,
  fulltextMaxTotalBytes: 209715200,
};

const iconState = {
  version: "0123456789abcdef",
  mode: "auto",
  color: "indigo",
  mark: { kind: "text", value: "DE" },
  rasters: [
    "tab-32.png",
    "app-180.png",
    "app-192.png",
    "app-512.png",
    "maskable-192.png",
    "maskable-512.png",
  ],
  manifestHref: "/manifest.webmanifest?v=test",
};

const iconCatalog = {
  colors: [{ id: "indigo", label: "靛蓝", value: "#3730A3" }],
  glyphs: [{ id: "terminal-window", label: "终端窗口", path: "M0 0" }],
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stub(enabled: boolean) {
  vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.includes("/api/tree")) return Promise.resolve(json(tree));
    if (url.includes("/api/meta")) {
      return Promise.resolve(json({ name: "demo", watchEnabled: true, fulltext: enabled }));
    }
    if (url.includes("/api/icon/options")) return Promise.resolve(json(iconCatalog));
    if (url.includes("/api/icon")) return Promise.resolve(json(iconState));
    if (url.includes("/api/config")) return Promise.resolve(json(config));
    if (url.includes("/api/fulltext")) {
      return Promise.resolve(
        json({ enabled, building: false, indexed: 1, total: 1, capped: false, results: [] }),
      );
    }
    return Promise.resolve(new Response("no", { status: 404 }));
  });
}

beforeEach(() => {
  sessionStorage.clear();
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    },
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("Workbench search view", () => {
  it("lists explorer, search and settings in that order", async () => {
    stub(false);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });
    const treeNav = view.getByRole("navigation", { name: "File tree" });
    expect(treeNav.closest(".mino-scrollbar-hidden")).not.toBeNull();
    const nav = view.getByRole("navigation", { name: "Activity" });
    const buttons = within(nav).getAllByRole("button");
    expect(buttons.map((b) => b.getAttribute("aria-label"))).toEqual(["Explorer", "搜索", "设置"]);
  });

  it("highlights only the open activity button", async () => {
    stub(true);
    const user = userEvent.setup();
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });

    const explorer = view.getByRole("button", { name: "Explorer" });
    const search = view.getByRole("button", { name: "搜索" });
    const settings = view.getByRole("button", { name: "设置" });
    expect(explorer.className).toContain("mino-selected");
    expect(search.className).not.toContain("mino-selected");
    expect(settings.className).not.toContain("mino-selected");

    await user.click(search);
    expect(search.className).toContain("mino-selected");
    expect(explorer.className).not.toContain("mino-selected");
    expect(settings.className).not.toContain("mino-selected");

    await user.click(settings);
    expect(settings.className).toContain("mino-selected");
    expect(explorer.className).not.toContain("mino-selected");
    expect(search.className).not.toContain("mino-selected");

    await user.click(settings);
    expect(explorer.className).not.toContain("mino-selected");
    expect(search.className).not.toContain("mino-selected");
    expect(settings.className).not.toContain("mino-selected");
  });

  it("opens search with Ctrl+Shift+F and closes on a second press", async () => {
    stub(true);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });

    await userEvent.keyboard("{Control>}{Shift>}f{/Shift}{/Control}");
    const box = await view.findByRole("searchbox", { name: "搜索内容" });
    await waitFor(() => expect(box).toHaveFocus());
    const search = view.getByRole("button", { name: "搜索" });
    expect(search).toHaveAttribute("aria-expanded", "true");

    await userEvent.keyboard("{Control>}{Shift>}f{/Shift}{/Control}");
    expect(search).toHaveAttribute("aria-expanded", "false");
    await waitFor(() => expect(search).toHaveFocus());
    expect(view.queryByRole("searchbox")).toBeNull();
  });

  it("keeps the query when switching views", async () => {
    stub(true);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });
    await userEvent.click(view.getByRole("button", { name: "搜索" }));
    const box = await view.findByRole("searchbox", { name: "搜索内容" });
    await userEvent.type(box, "全文");

    await userEvent.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("button", { name: "a.md" })).toBeTruthy();
    await userEvent.click(view.getByRole("button", { name: "搜索" }));
    expect(view.getByRole("searchbox", { name: "搜索内容" })).toHaveValue("全文");
  });

  it("jumps to the workspace settings when the index is off", async () => {
    stub(false);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });
    await userEvent.click(view.getByRole("button", { name: "搜索" }));
    await userEvent.click(view.getByRole("button", { name: "在设置里开启" }));

    const heading = await view.findByRole("heading", { name: "工作区" });
    expect(heading).toBeTruthy();
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
  });
});
