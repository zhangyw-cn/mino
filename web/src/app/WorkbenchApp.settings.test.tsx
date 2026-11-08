import { cleanup, render, waitFor, within } from "@testing-library/react";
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

function stubApis(hooks?: {
  configGet?: () => Response | Promise<Response>;
  configPatch?: (body: string) => Response | Promise<Response>;
}) {
  const calls: { url: string; method: string; body: string | null }[] = [];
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
    expect(activityButtons).toHaveLength(2);
    expect(activityButtons[0]).toHaveAccessibleName("Explorer");
    expect(activityButtons[1]).toHaveAccessibleName("设置");
    expect(activityButtons[1].className).toContain("mt-auto");

    const explorer = view.getByRole("button", { name: "Explorer" });
    const settings = view.getByRole("button", { name: "设置" });
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(settings).not.toHaveAttribute("aria-pressed");
    const explorerAside = view.getByRole("complementary", { name: "Explorer" });
    expect(within(explorerAside).queryByRole("button", { name: "设置" })).toBeNull();

    await user.click(await view.findByRole("button", { name: "docs" }));
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();

    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("notes");
    const aside = view.getByRole("complementary", { name: "设置" });
    expect(aside.firstElementChild).toHaveTextContent("设置");
    expect(within(aside).queryByRole("button", { name: "Expand all" })).toBeNull();
    expect(within(aside).queryByRole("button", { name: "Collapse all" })).toBeNull();
    expect(within(aside).getByRole("button", { name: "Collapse settings" })).toBeTruthy();
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(explorer).toHaveAttribute("aria-expanded", "false");

    await user.click(view.getByRole("radio", { name: "标宽" }));
    await waitFor(() => {
      expect(patchBodies(calls)).toEqual([JSON.stringify({ previewWidth: "standard" })]);
    });

    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(explorer);
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.getByRole("button", { name: "sample.md" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Expand all" })).toBeTruthy();
    expect(view.getByRole("button", { name: "Collapse explorer" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(explorer).toHaveAttribute("aria-expanded", "true");
    await user.click(settings);
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
  });

  it("closes quick open without leaving settings", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "demo" }));
    expect(view.getByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(view.queryByRole("dialog")).toBeNull();
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    await user.keyboard("{Escape}");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(settings).toHaveAttribute("aria-expanded", "true");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });

  it("closes only the width menu on the first Escape", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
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
    expect(settings).toHaveAttribute("aria-expanded", "true");
  });

  it("keeps the draft while the sidebar is collapsed", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(view.getByRole("button", { name: "Collapse settings" }));
    expect(settings).toHaveAttribute("aria-expanded", "false");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
    await user.click(settings);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("notesz");
    expect(view.getByRole("button", { name: "Collapse settings" })).toBeTruthy();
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
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
    expect(view.queryByRole("button", { name: "docs" })).toBeNull();
  });

  it("drops the draft when Explorer opens a collapsed settings view", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const settings = view.getByRole("button", { name: "设置" });
    await user.click(settings);
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.type(name, "z");
    await user.click(settings);
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("button", { name: "docs" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(settings);
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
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
    const name = await view.findByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "later");
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "Explorer" }));
    await user.click(view.getByRole("button", { name: "设置" }));
    const again = await view.findByRole("textbox", { name: "名称" });
    expect(again).toHaveValue("notes");
    await user.type(again, "x");
    resolveSave(json({ ...config, name: "later" }));
    await waitFor(() => expect(again).toHaveValue("later"));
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
    expect(await view.findByRole("textbox", { name: "名称" })).toHaveValue("notes");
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
    await user.click(view.getByRole("button", { name: "设置" }));
    await view.findByRole("radio", { name: "全宽" });
    await user.click(view.getByRole("radio", { name: "标宽" }));
    expect(await view.findByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(await view.findByRole("status")).toHaveTextContent("已保存。重启 mino 后生效。");
    expect(view.getByRole("radio", { name: "标宽" })).toBeChecked();
    expect(view.getByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
  });

  it("closes quick open and leaves the width menu open", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    await user.click(view.getByRole("button", { name: "设置" }));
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
});
