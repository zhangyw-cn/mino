import { cleanup, render, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { SearchPane, isSearchHotkey } from "./SearchPane";

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const hit = {
  enabled: true,
  building: false,
  indexed: 2,
  total: 2,
  capped: false,
  results: [
    {
      path: "docs/sample.md",
      matches: 3,
      truncated: false,
      snippets: [{ text: "全文搜索支持索引", ranges: [[0, 2]] }],
    },
  ],
};

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("isSearchHotkey", () => {
  it("requires ctrl or meta plus shift", () => {
    expect(isSearchHotkey({ key: "F", ctrlKey: true, shiftKey: true } as KeyboardEvent)).toBe(true);
    expect(isSearchHotkey({ key: "f", metaKey: true, shiftKey: true } as KeyboardEvent)).toBe(true);
    expect(isSearchHotkey({ key: "f", ctrlKey: true } as KeyboardEvent)).toBe(false);
    expect(isSearchHotkey({ key: "f", ctrlKey: true, shiftKey: true, altKey: true } as KeyboardEvent)).toBe(false);
    expect(isSearchHotkey({ key: "p", ctrlKey: true, shiftKey: true } as KeyboardEvent)).toBe(false);
  });
});

describe("SearchPane", () => {
  it("shows the enable call to action when the index is off", async () => {
    const onEnable = vi.fn();
    const view = render(
      <SearchPane enabled={false} onEnable={onEnable} onOpenPath={() => {}} focusToken={0} query="" onQueryChange={() => {}} />,
    );
    expect(view.getByText("全文索引未开启")).toBeTruthy();
    expect(view.queryByRole("searchbox")).toBeNull();
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(
      view.getByRole("button", { name: "在设置里开启" }),
    );
    expect(onEnable).toHaveBeenCalled();
  });

  it("debounces requests and renders highlighted snippets", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json(hit));
    });

    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0]).toContain("q=" + encodeURIComponent("全文"));
    expect(await view.findByText("全文")).toBeTruthy();
    expect(view.container.querySelectorAll("mark").length).toBe(1);
  });

  it("opens a file when a snippet is clicked", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json(hit)));
    const onOpenPath = vi.fn();
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const snippet = await view.findByTitle("全文搜索支持索引");
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
    expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
  });

  it("reports a failed request", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json({ error: "boom" }, 500)));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="x" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    expect(await view.findByText("搜索失败，请重试")).toBeTruthy();
  });
});
