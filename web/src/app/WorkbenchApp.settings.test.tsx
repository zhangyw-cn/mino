import { act, cleanup, render, waitFor, within } from "@testing-library/react";
import { isInaccessible } from "@testing-library/dom";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { WorkbenchApp } from "./WorkbenchApp";

const tree = {
  name: "",
  path: "",
  type: "dir",
  children: [
    {
      name: "docs",
      path: "docs",
      type: "dir",
      children: [{ name: "sample.md", path: "docs/sample.md", type: "file" }],
    },
  ],
};

const config = {
  name: "notes",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "full",
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const emptyLLM = {
  displayName: "",
  baseUrl: "",
  protocol: "openai-completions",
  keyConfigured: false,
  defaultModel: "",
  models: [] as { id: string; name: string }[],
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

function stubApis(hooks?: {
  configGet?: () => Response | Promise<Response>;
  configPatch?: (body: string) => Response | Promise<Response>;
  iconGet?: (read: number) => Response | Promise<Response>;
  llmGet?: () => Response | Promise<Response>;
  llmPut?: (body: string) => Response | Promise<Response>;
}) {
  const calls: { url: string; method: string; body: string | null }[] = [];
  let iconReads = 0;
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? "GET";
    const body = typeof init?.body === "string" ? init.body : null;
    calls.push({ url, method, body });
    if (url.includes("/api/tree")) return Promise.resolve(json(tree));
    if (url.includes("/api/meta")) {
      return Promise.resolve(json({ name: "demo", watchEnabled: true }));
    }
    if (url.includes("/api/config") && method === "PATCH") {
      const sent = JSON.parse(body || "{}") as Record<string, unknown>;
      return Promise.resolve(hooks?.configPatch?.(body ?? "") ?? json({ ...config, ...sent }));
    }
    if (url.includes("/api/config")) {
      return Promise.resolve(hooks?.configGet?.() ?? json(config));
    }
    if (url.includes("/api/icon/options")) return Promise.resolve(json(iconCatalog));
    if (url.includes("/api/icon")) {
      iconReads += 1;
      return Promise.resolve(hooks?.iconGet?.(iconReads) ?? json(iconState));
    }
    if (url.includes("/api/dev/llm/settings") && method === "GET") {
      return Promise.resolve(hooks?.llmGet?.() ?? json(emptyLLM));
    }
    if (url.includes("/api/dev/llm/settings") && method === "PUT") {
      return Promise.resolve(hooks?.llmPut?.(body ?? "") ?? new Response("no", { status: 404 }));
    }
    return Promise.resolve(new Response("no", { status: 404 }));
  });
  return calls;
}

function patchBodies(calls: { method: string; body: string | null }[]) {
  return calls.filter((call) => call.method === "PATCH").map((call) => call.body);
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

describe("Workbench settings", () => {
  it("opens settings from the activity bar and drops the draft on Explorer", async () => {
    const user = userEvent.setup();
    const calls = stubApis();
    const view = render(<WorkbenchApp />);
    const activity = view.getByRole("navigation", { name: "Activity" });
    const activityButtons = within(activity).getAllByRole("button");
    expect(activityButtons).toHaveLength(3);
    expect(activityButtons[0]).toHaveAccessibleName("Explorer");
    expect(activityButtons[1]).toHaveAccessibleName("搜索");
    expect(activityButtons[2]).toHaveAccessibleName("设置");
    expect(
      activityButtons[0].compareDocumentPosition(activityButtons[2]) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    const explorer = view.getByRole("button", { name: "Explorer" });
    const settings = view.getByRole("button", { name: "设置" });
    expect(explorer).toHaveAttribute("aria-controls", "sidebar");
    expect(settings).toHaveAttribute("aria-controls", "sidebar");
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(settings).not.toHaveAttribute("aria-pressed");
    const explorerAside = view.getByRole("complementary", { name: "Explorer" });
    expect(explorerAside).toHaveAttribute("id", "sidebar");
    expect(within(explorerAside).queryByRole("button", { name: "设置" })).toBeNull();

    await user.click(await view.findByRole("button", { name: "docs" }));
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();

    await user.click(settings);
    const aside = view.getByRole("complementary", { name: "设置" });
    expect(aside.firstElementChild).toHaveTextContent("设置");
    expect(within(aside).queryByRole("button", { name: "Expand all" })).toBeNull();
    expect(within(aside).queryByRole("button", { name: "Collapse all" })).toBeNull();
    expect(within(aside).queryByRole("button", { name: "Collapse settings" })).toBeNull();
    const collapseSettings = view.getByRole("button", { name: "Collapse settings" });
    expect(aside.contains(collapseSettings)).toBe(false);
    expect(view.getByRole("region", { name: "设置页" }).contains(collapseSettings)).toBe(true);
    const previewCategory = within(aside).getByRole("button", { name: "预览" });
    const workspaceCategory = within(aside).getByRole("button", { name: "工作区" });
    expect(
      previewCategory.compareDocumentPosition(workspaceCategory) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(previewCategory).toHaveAttribute("aria-current", "true");
    expect(previewCategory.className).toContain("mino-selected");
    expect(view.getByRole("heading", { name: "预览" })).toBeTruthy();
    expect(await view.findByRole("radio", { name: "全宽" })).toBeChecked();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(isInaccessible(view.getByText("No file selected"))).toBe(true);
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(explorer).toHaveAttribute("aria-expanded", "false");

    await user.click(view.getByRole("radio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls)).toEqual([JSON.stringify({ previewWidth: "standard" })]);
    });

    await user.click(workspaceCategory);
    const name = view.getByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("notes");
    expect(view.queryByRole("radio", { name: "标宽" })).toBeNull();
    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("renamed");

    await user.click(explorer);
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Expand all" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Collapse explorer" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    await user.click(view.getByRole("button", { name: "Collapse explorer" }));
    expect(explorer).toHaveFocus();
    expect(explorer).toHaveAttribute("aria-expanded", "false");
    await user.click(settings);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });

  it("closes quick open without leaving settings", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "demo" }));
    expect(view.getByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });

  it("closes only the width menu on the first Escape", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "unsaved");

    await user.click(view.getByRole("button", { name: "demo" }));
    await user.type(view.getByRole("combobox"), "sample");
    await user.click(await view.findByRole("option"));
    expect(view.queryByRole("dialog")).toBeNull();

    const width = await view.findByRole("button", { name: "全宽" });
    await user.click(width);
    expect(width).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("unsaved");
    expect(settings).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("unsaved");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(settings).toHaveAttribute("aria-expanded", "true");
  });

  it("keeps the draft and the preview iframe while the sidebar is collapsed", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(await view.findByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    const iframe = await waitFor(() => {
      const node = view.container.querySelector("iframe");
      expect(node).toBeTruthy();
      return node;
    });
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "z");
    expect(isInaccessible(view.getByText("docs / sample.md"))).toBe(true);
    await user.click(view.getByRole("button", { name: "Collapse settings" }));
    expect(settings).toHaveFocus();
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "预览" })).toBeNull();
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
    expect(view.getByText("docs / sample.md")).toBeTruthy();
    expect(isInaccessible(view.getByText("docs / sample.md"))).toBe(false);
    expect(view.container.querySelector("iframe")).toBe(iframe);
    await user.click(settings);
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(view.container.querySelector("iframe")).toBe(iframe);
  });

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
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("radio", { name: "全宽" })).toBeChecked();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });

  it("drops the draft when Explorer opens a collapsed settings view", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(settings);
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(settings);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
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
    await user.click(await view.findByRole("button", { name: "工作区" }));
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
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    expect(again).toHaveValue("notes");
    await user.type(again, "x");
    resolveSave(json({ ...config, name: "later" }));
    await waitFor(() => expect(again).toHaveValue("notesx"));
  });

  it("applies an in-flight workspace save when the form was not edited again", async () => {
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
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    expect(again).toHaveValue("notes");
    resolveSave(json({ ...config, name: "later" }));
    await waitFor(() => expect(again).toHaveValue("later"));
  });

  it("keeps a newer workspace save when an older one finishes later", async () => {
    const user = userEvent.setup();
    const pending: Array<(response: Response) => void> = [];
    stubApis({
      configPatch(body) {
        const sent = JSON.parse(body) as Record<string, unknown>;
        if ("previewWidth" in sent) return json({ ...config, previewWidth: sent.previewWidth });
        return new Promise((resolve) => {
          pending.push(resolve);
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "first");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(pending).toHaveLength(1));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    await user.clear(again);
    await user.type(again, "second");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(pending).toHaveLength(2));
    pending[0](json({ ...config, name: "first" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("second");
    pending[1](json({ ...config, name: "second" }));
    await waitFor(() => expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("second"));
  });

  it("patches preview width from the status bar", async () => {
    const user = userEvent.setup();
    const calls = stubApis();
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "docs" });
    await user.click(view.getByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    await user.click(await view.findByRole("button", { name: "全宽" }));
    await user.click(view.getByRole("menuitemradio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls).at(-1)).toBe(JSON.stringify({ previewWidth: "standard" }));
    });
  });

  it("does not start another config read while the first one is still running", async () => {
    const user = userEvent.setup();
    let reads = 0;
    let resolveGet: (response: Response) => void = () => {};
    stubApis({
      configGet() {
        reads += 1;
        return new Promise((resolve) => {
          resolveGet = resolve;
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(reads).toBe(1);
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "重试" })).toBeNull();
    resolveGet(json(config));
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(reads).toBe(1);
  });

  it("retries a failed config read when settings open", async () => {
    const user = userEvent.setup();
    let reads = 0;
    stubApis({
      configGet() {
        reads += 1;
        if (reads < 3) return json({ error: "无法读取配置" }, 500);
        return json(config);
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(view.getByRole("radio", { name: "较宽" })).toBeTruthy();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(await view.findByRole("button", { name: "重试" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(reads).toBe(2);
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
  });

  it("shows the form when opening settings retries a failed read", async () => {
    const user = userEvent.setup();
    let reads = 0;
    stubApis({
      configGet() {
        reads += 1;
        if (reads === 1) return json({ error: "无法读取配置" }, 500);
        return json(config);
      },
    });
    const view = render(<WorkbenchApp />);
    await waitFor(() => expect(reads).toBe(1));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(await view.findByRole("radio", { name: "全宽" })).toBeChecked();
    expect(view.queryByRole("button", { name: "重试" })).toBeNull();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.queryByRole("button", { name: "重试" })).toBeNull();
  });

  it("keeps a newer width when the config read arrives late", async () => {
    const user = userEvent.setup();
    let resolveGet: (response: Response) => void = () => {};
    const pending = new Promise<Response>((resolve) => {
      resolveGet = resolve;
    });
    stubApis({
      configGet() {
        return pending;
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(await view.findByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    await user.click(await view.findByRole("button", { name: "较宽" }));
    await user.click(view.getByRole("menuitemradio", { name: "标宽" }));
    resolveGet(json({ ...config, previewWidth: "full" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(await view.findByRole("radio", { name: "标宽" })).toBeChecked();
  });

  it("keeps a newer width when a workspace save returns the file width", async () => {
    const user = userEvent.setup();
    stubApis({
      configPatch(body) {
        const sent = JSON.parse(body) as Record<string, unknown>;
        if ("previewWidth" in sent) return json({ error: "无法写入配置" }, 500);
        return json({ ...config, ...sent, previewWidth: "full" });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(await view.findByRole("button", { name: "docs" }));
    await user.click(view.getByRole("button", { name: "sample.md" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await view.findByRole("radio", { name: "全宽" });
    await user.click(view.getByRole("radio", { name: "标宽" }));
    expect(await view.findByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
    expect(view.getByRole("button", { name: "标宽" })).toHaveAttribute("title", "预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.queryByRole("alert")).toBeNull();
    expect(view.getByRole("button", { name: "标宽" })).toHaveAttribute("title", "预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(await view.findByRole("status")).toHaveTextContent(
      "已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。",
    );
    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    expect(view.getByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
  });

  it("closes quick open and leaves the width menu open", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    await view.findByRole("textbox", { name: "名称" });
    await user.click(view.getByRole("button", { name: "demo" }));
    await user.type(view.getByRole("combobox"), "sample");
    await user.click(await view.findByRole("option"));
    const width = await view.findByRole("button", { name: "全宽" });
    await user.click(width);
    expect(width).toHaveAttribute("aria-expanded", "true");
    await user.keyboard("{Control>}p{/Control}");
    expect(view.getByRole("dialog")).toBeTruthy();
    expect(width).toHaveAttribute("aria-expanded", "true");
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(width).toHaveAttribute("aria-expanded", "true");
    expect(view.getByRole("textbox", { name: "名称" })).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(width).toHaveAttribute("aria-expanded", "false");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("button", { name: "设置" })).toHaveAttribute("aria-expanded", "true");
  });

  it("ignores an older failed width write", async () => {
    const user = userEvent.setup();
    const pending: {
      resolve: (response: Response) => void;
      reject: (error: Error) => void;
    }[] = [];
    stubApis({
      configPatch() {
        return new Promise((resolve, reject) => {
          pending.push({ resolve, reject });
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await view.findByRole("radio", { name: "全宽" });
    await user.click(view.getByRole("radio", { name: "标宽" }));
    await user.click(view.getByRole("radio", { name: "较宽" }));
    await waitFor(() => expect(pending).toHaveLength(2));
    pending[1].resolve(json({ ...config, previewWidth: "wide" }));
    pending[0].reject(new Error("late"));
    await waitFor(() => expect(view.queryByRole("alert")).toBeNull());
    expect(view.getByRole("radio", { name: "较宽" })).toBeChecked();
  });

  it("shows a model reload failure on 模型 after settings are already loaded", async () => {
    const user = userEvent.setup();
    let gets = 0;
    stubApis({
      llmGet() {
        gets += 1;
        if (gets === 1) return json({ ...emptyLLM, displayName: "conn" });
        return json({ error: "无法读取模型配置" }, 500);
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(await view.findByRole("textbox", { name: "显示名" })).toHaveValue("conn");

    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await waitFor(() => expect(gets).toBe(2));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    expect(view.queryByText("无法读取模型配置")).toBeNull();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.queryByText("无法读取模型配置")).toBeNull();
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(view.getByRole("alert")).toHaveTextContent("无法读取模型配置");
    expect(view.getByRole("button", { name: "重试" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "显示名" })).toBeNull();
  });

  it("keeps a saved model connection when an older read finishes later", async () => {
    const user = userEvent.setup();
    let gets = 0;
    let resolveLate: (response: Response) => void = () => {};
    const loaded = {
      ...emptyLLM,
      displayName: "loaded",
      baseUrl: "https://example.test/v1",
    };
    stubApis({
      llmGet() {
        gets += 1;
        if (gets === 1) return json(loaded);
        return new Promise((resolve) => {
          resolveLate = resolve;
        });
      },
      llmPut(body) {
        const sent = JSON.parse(body) as {
          displayName: string;
          baseUrl: string;
          protocol: string;
          defaultModel: string;
          models: { id: string; name: string }[];
        };
        return json({
          displayName: sent.displayName,
          baseUrl: sent.baseUrl,
          protocol: sent.protocol,
          keyConfigured: false,
          defaultModel: sent.defaultModel,
          models: sent.models,
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(await view.findByRole("textbox", { name: "显示名" })).toHaveValue("loaded");

    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await waitFor(() => expect(gets).toBe(2));
    await user.click(view.getByRole("button", { name: "模型" }));
    const name = await view.findByRole("textbox", { name: "显示名" });
    expect(name).toHaveValue("loaded");
    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => {
      expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("renamed");
      expect(view.getByRole("status")).toHaveTextContent("已保存。下次对话即生效。");
    });

    resolveLate(json(loaded));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("renamed");
    expect(view.getByRole("textbox", { name: "API 地址" })).toHaveValue("https://example.test/v1");
  });

  it("keeps the saved model name when a read starts during the save", async () => {
    const user = userEvent.setup();
    let gets = 0;
    let puts = 0;
    let putBody = "";
    let resolvePut: (response: Response) => void = () => {};
    let resolveGet: (response: Response) => void = () => {};
    const loaded = {
      ...emptyLLM,
      displayName: "loaded",
      baseUrl: "https://example.test/v1",
    };
    stubApis({
      llmGet() {
        gets += 1;
        if (gets === 1) return json(loaded);
        return new Promise((resolve) => {
          resolveGet = resolve;
        });
      },
      llmPut(body) {
        puts += 1;
        putBody = body;
        return new Promise((resolve) => {
          resolvePut = resolve;
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "模型" }));
    const name = await view.findByRole("textbox", { name: "显示名" });
    expect(name).toHaveValue("loaded");
    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(puts).toBe(1));

    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await waitFor(() => expect(gets).toBe(2));
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(await view.findByRole("textbox", { name: "显示名" })).toHaveValue("loaded");

    const sent = JSON.parse(putBody) as {
      displayName: string;
      baseUrl: string;
      protocol: string;
      defaultModel: string;
      models: { id: string; name: string }[];
    };
    resolvePut(
      json({
        displayName: sent.displayName,
        baseUrl: sent.baseUrl,
        protocol: sent.protocol,
        keyConfigured: false,
        defaultModel: sent.defaultModel,
        models: sent.models,
      }),
    );
    await waitFor(() => expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("renamed"));

    resolveGet(json(loaded));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("renamed");
  });

  it("queues overlapping model saves and keeps the later connection", async () => {
    const user = userEvent.setup();
    let puts = 0;
    const pending: { body: string; resolve: (response: Response) => void }[] = [];
    const loaded = {
      ...emptyLLM,
      displayName: "loaded",
      baseUrl: "https://example.test/v1",
    };
    stubApis({
      llmGet: () => json(loaded),
      llmPut(body) {
        puts += 1;
        return new Promise((resolve) => {
          pending.push({ body, resolve });
        });
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "模型" }));
    const name = await view.findByRole("textbox", { name: "显示名" });
    expect(name).toHaveValue("loaded");
    await user.clear(name);
    await user.type(name, "first");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(puts).toBe(1));

    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "模型" }));
    await waitFor(() => expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("loaded"));
    const again = view.getByRole("textbox", { name: "显示名" });
    await user.clear(again);
    await user.type(again, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(puts).toBe(1);

    const first = JSON.parse(pending[0].body) as {
      displayName: string;
      baseUrl: string;
      protocol: string;
      defaultModel: string;
      models: { id: string; name: string }[];
    };
    expect(first.displayName).toBe("first");
    pending[0].resolve(
      json({
        displayName: "older-connection",
        baseUrl: "https://older.example/v1",
        protocol: first.protocol,
        keyConfigured: false,
        defaultModel: first.defaultModel,
        models: first.models,
      }),
    );
    await waitFor(() => expect(puts).toBe(2));
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("later");
    expect(view.getByRole("textbox", { name: "API 地址" })).toHaveValue("https://example.test/v1");

    const second = JSON.parse(pending[1].body) as typeof first;
    expect(second.displayName).toBe("later");
    expect(second.baseUrl).toBe("https://example.test/v1");
    pending[1].resolve(
      json({
        displayName: second.displayName,
        baseUrl: second.baseUrl,
        protocol: second.protocol,
        keyConfigured: false,
        defaultModel: second.defaultModel,
        models: second.models,
      }),
    );
    await waitFor(() => {
      expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("later");
      expect(view.getByRole("textbox", { name: "API 地址" })).toHaveValue("https://example.test/v1");
      expect(view.getByRole("status")).toHaveTextContent("已保存。下次对话即生效。");
    });
    expect(puts).toBe(2);
  });

  it("gives the settings nav a clamped track", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const main = view.container.querySelector("main");
    expect(main?.className).toContain(
      "grid-cols-[var(--mino-height-activity)_min(var(--mino-sidebar-width),32vw)_1fr]",
    );
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(main?.className).toContain("grid-rows-[minmax(0,1fr)]");
    expect(main?.className).toContain(
      "grid-cols-[var(--mino-height-activity)_clamp(168px,calc(100%-var(--mino-height-activity)-320px),220px)_minmax(0,1fr)]",
    );
    const root = view.container.firstElementChild;
    expect(root?.className).toContain("h-screen");
    expect(root?.className).toContain("overflow-hidden");
    expect(root?.className).toContain("min-w-[528px]");
    const page = view.getByRole("region", { name: "设置页" });
    const scroller = page.querySelector(":scope > div > .mino-scrollbar-hidden");
    expect(scroller?.className).toContain("overflow-y-auto");
    await user.click(view.getByRole("button", { name: "Collapse settings" }));
    expect(main?.className).toContain("grid-cols-[var(--mino-height-activity)_0px_1fr]");
  });

  it("updates the tab icon after saving an icon", async () => {
    const user = userEvent.setup();
    const v1 = {
      ...iconState,
      version: "v1",
      manifestHref: "/manifest.webmanifest?v=v1",
    };
    const v2 = {
      ...iconState,
      version: "v2",
      mode: "custom",
      color: "indigo",
      mark: { kind: "glyph", value: "terminal-window" },
      manifestHref: "/manifest.webmanifest?v=v2",
    };
    let iconReads = 0;
    const calls = stubApis({
      iconGet() {
        iconReads += 1;
        return json(iconReads === 1 ? v1 : v2);
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const color = await view.findByRole("button", { name: "靛蓝" });
    await waitFor(() => expect(color).toBeEnabled());
    await user.click(color);
    const glyph = view.getByRole("button", { name: "终端窗口" });
    await waitFor(() => expect(glyph).toBeEnabled());
    await user.click(glyph);
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => {
      expect(patchBodies(calls)).toEqual([expect.stringContaining('"icon"')]);
    });
    expect(JSON.parse(patchBodies(calls)[0] ?? "{}")).toMatchObject({
      icon: { mode: "custom", color: "indigo", glyph: "terminal-window" },
    });
    await waitFor(() => {
      expect(
        document.head.querySelector('link[rel="icon"][type="image/svg+xml"]'),
      ).toHaveAttribute("href", "/icons/v2/tab.svg");
    });
    expect(iconReads).toBe(2);
  });

  it("keeps the save successful when the icon refresh fails", async () => {
    const user = userEvent.setup();
    let iconReads = 0;
    stubApis({
      iconGet() {
        iconReads += 1;
        return iconReads === 1
          ? json(iconState)
          : json({ error: "无法读取图标设置" }, 500);
      },
    });
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
    await user.click(view.getByRole("button", { name: "工作区" }));
    const color = await view.findByRole("button", { name: "靛蓝" });
    await waitFor(() => expect(color).toBeEnabled());
    await user.click(color);
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(await view.findByRole("status")).toHaveTextContent(
      "已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。",
    );
    await waitFor(() => expect(view.getByText("无法读取图标设置")).toBeTruthy());
    expect(iconReads).toBe(2);
  });
});
