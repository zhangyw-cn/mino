import { useState } from "react";
import { act, cleanup, fireEvent, render, waitFor } from "@testing-library/react";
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

function SearchHarness({ initialQuery }: { initialQuery: string }) {
  const [query, setQuery] = useState(initialQuery);
  return (
    <SearchPane
      enabled
      onEnable={() => {}}
      onOpenPath={() => {}} onOpenSnippet={() => {}}
      focusToken={0}
      query={query}
      onQueryChange={setQuery}
    />
  );
}

function queryOf(url: string) {
  return new URL(url, "http://localhost").searchParams.get("q");
}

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
  it("keeps the results list as an overlay scroll area", () => {
    const view = render(
      <SearchPane
        enabled
        onEnable={() => {}}
        onOpenPath={() => {}}
        onOpenSnippet={() => {}}
        focusToken={0}
        query=""
        onQueryChange={() => {}}
      />,
    );
    const list = view.getByRole("list", { name: "搜索结果" });
    expect(list.tagName).toBe("UL");
    expect(list.className).toContain("mino-scrollbar-hidden");
    expect(list.parentElement?.className).toContain("relative");
  });

  it("shows the enable call to action when the index is off", async () => {
    const onEnable = vi.fn();
    const view = render(
      <SearchPane enabled={false} onEnable={onEnable} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="" onQueryChange={() => {}} />,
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
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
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
      <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const snippet = await view.findByTitle("全文搜索支持索引");
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
    expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
  });

  it("reports a failed request", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json({ error: "boom" }, 500)));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="x" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    expect(await view.findByText("搜索失败，请重试")).toBeTruthy();
  });

  it("searches the committed Chinese string after composition", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json(hit));
    });

    const view = render(<SearchHarness initialQuery="你" />);
    await vi.advanceTimersByTimeAsync(300);
    expect(await view.findByText("sample.md")).toBeTruthy();

    const box = view.getByRole("searchbox");
    fireEvent.compositionStart(box);
    fireEvent.input(box, { target: { value: "你h" }, isComposing: true });
    await vi.advanceTimersByTimeAsync(300);

    fireEvent.input(box, { target: { value: "你好" }, isComposing: true });
    fireEvent.compositionEnd(box);
    await vi.advanceTimersByTimeAsync(300);

    fireEvent.input(box, { target: { value: "" } });
    await vi.advanceTimersByTimeAsync(300);
    fireEvent.compositionStart(box);
    fireEvent.input(box, { target: { value: "你" }, isComposing: true });
    fireEvent.compositionEnd(box);
    await vi.advanceTimersByTimeAsync(300);

    expect(calls.map(queryOf)).toEqual(["你", "你好", "", "你"]);
  });

  it("ignores an in-flight response after composition starts", async () => {
    const calls: string[] = [];
    const pending: Array<(value: Response) => void> = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return new Promise<Response>((resolve) => {
        pending.push(resolve);
      });
    });

    const view = render(<SearchHarness initialQuery="你" />);
    await vi.advanceTimersByTimeAsync(300);
    expect(calls.map(queryOf)).toEqual(["你"]);
    pending[0](json(hit));
    expect(await view.findByText("sample.md")).toBeTruthy();

    fireEvent.input(view.getByRole("searchbox"), { target: { value: "mino" } });
    await vi.advanceTimersByTimeAsync(300);
    expect(calls.map(queryOf)).toEqual(["你", "mino"]);

    fireEvent.compositionStart(view.getByRole("searchbox"));
    pending[1](
      json({ enabled: true, building: false, indexed: 1, total: 1, capped: false, results: [] }),
    );
    await act(async () => {
      await Promise.resolve();
    });
    expect(view.getByText("sample.md")).toBeTruthy();
    expect(view.queryByText("没有匹配的内容")).toBeNull();
    expect(view.queryByText("搜索失败，请重试")).toBeNull();
  });

  it("does not poll while a composition is in progress", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json({ ...hit, building: true }));
    });

    const view = render(<SearchHarness initialQuery="你" />);
    await vi.advanceTimersByTimeAsync(300);
    expect(await view.findByText("sample.md")).toBeTruthy();
    await vi.advanceTimersByTimeAsync(1000);
    expect(calls.map(queryOf)).toEqual(["你", "你"]);

    const box = view.getByRole("searchbox");
    fireEvent.compositionStart(box);
    fireEvent.input(box, { target: { value: "你h" }, isComposing: true });
    await vi.advanceTimersByTimeAsync(1000);
    expect(calls.map(queryOf)).toEqual(["你", "你"]);
  });

  it("resumes searching when compositionend never arrives", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json(hit));
    });

    const view = render(<SearchHarness initialQuery="你" />);
    await vi.advanceTimersByTimeAsync(300);
    const box = view.getByRole("searchbox");
    fireEvent.compositionStart(box);
    fireEvent.input(box, { target: { value: "你h" }, isComposing: true });
    await vi.advanceTimersByTimeAsync(300);
    fireEvent.input(box, { target: { value: "你好" } });
    await vi.advanceTimersByTimeAsync(300);
    expect(calls.map(queryOf)).toEqual(["你", "你好"]);
  });

  it("enter searches the input value immediately after composition", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json(hit));
    });

    const view = render(<SearchHarness initialQuery="你" />);
    await vi.advanceTimersByTimeAsync(300);
    const box = view.getByRole("searchbox");
    fireEvent.compositionStart(box);
    fireEvent.input(box, { target: { value: "你h" }, isComposing: true });
    fireEvent.compositionEnd(box, { target: { value: "你好" } });
    fireEvent.keyDown(box, { key: "Enter" });
    await vi.advanceTimersByTimeAsync(300);
    expect(calls.map(queryOf)).toEqual(["你", "你好"]);
  });

  it("searches the edited string when a plain edit follows the commit", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json(hit));
    });

    const view = render(<SearchHarness initialQuery="你" />);
    await vi.advanceTimersByTimeAsync(300);
    const box = view.getByRole("searchbox");
    fireEvent.compositionStart(box);
    fireEvent.input(box, { target: { value: "你h" }, isComposing: true });
    fireEvent.input(box, { target: { value: "你好" }, isComposing: true });
    fireEvent.compositionEnd(box);
    await vi.advanceTimersByTimeAsync(100);
    fireEvent.input(box, { target: { value: "你" } });
    await vi.advanceTimersByTimeAsync(300);
    expect(calls.map(queryOf)).toEqual(["你", "你"]);
  });

  it("shows the file name, directory, and match badge on one row", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json(hit)));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("docs/sample.md");
    expect(file).toHaveTextContent("sample.md");
    expect(file).toHaveTextContent("docs");
    expect(file.querySelector("span.border-split")).toHaveTextContent("3");
    expect(view.getByRole("searchbox").parentElement?.className).toContain("border-line");
    expect(view.getByRole("searchbox").parentElement?.className).toContain("bg-canvas");
    expect(view.getByRole("searchbox").parentElement?.className).toContain("h-settings");

    const row = file.querySelector(".h-row");
    const name = [...file.querySelectorAll("span")].find((el) => el.textContent === "sample.md");
    const directory = [...file.querySelectorAll("span")].find((el) => el.textContent === "docs");
    const badge = file.querySelector("span.border-split");
    expect(row?.className).toContain("overflow-hidden");
    expect(row?.className).toContain("items-baseline");
    expect(file.querySelector("svg")?.classList.contains("self-center")).toBe(true);
    expect(name?.parentElement).toBe(row);
    expect(name?.className).toContain("truncate");
    expect(name?.style.flexGrow).toBe("0");
    expect(name?.style.flexShrink).toBe("1");
    expect(name?.style.flexBasis).toBe("auto");
    expect(name?.style.minWidth).toBe("4.5em");
    expect(name?.style.lineHeight).toBe("var(--mino-height-row)");
    expect(directory?.parentElement).toBe(row);
    expect(directory?.style.flexGrow).toBe("1");
    expect(directory?.style.maxWidth).toBe("42%");
    expect(directory?.style.flexShrink).toBe("1");
    expect(directory?.style.flexBasis).toBe("0px");
    expect(directory?.style.direction).toBe("rtl");
    expect(directory?.style.textAlign).toBe("right");
    expect(directory?.style.textOverflow).toBe("ellipsis");
    expect(directory?.style.overflow).toBe("hidden");
    expect(directory?.style.whiteSpace).toBe("nowrap");
    expect(directory?.style.marginLeft).toBe("auto");
    expect(directory?.className).not.toContain("truncate");
    expect(directory?.querySelector("span")?.style.direction).toBe("ltr");
    expect(directory?.querySelector("span")?.style.unicodeBidi).toBe("isolate");
    expect(directory?.nextElementSibling).toBe(badge);
    expect(badge?.className).toContain("self-center");
    expect(badge?.parentElement).toBe(row);
    expect((badge as HTMLElement).style.marginLeft).toBe("");
  });

  it("draws tree lines on snippets and hides lines and snippets when collapsed", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json(hit)));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("docs/sample.md");
    const snippet = view.getByTitle("全文搜索支持索引");
    expect(file).not.toHaveTextContent("全文搜索支持索引");
    expect(snippet.querySelector(".mino-tree-lines")).not.toBeNull();

    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(file);
    const item = file.closest("li");
    expect(view.queryByTitle("全文搜索支持索引")).toBeNull();
    expect(file).not.toHaveTextContent("全文搜索支持索引");
    expect(item?.querySelector(".mino-tree-lines")).toBeNull();
    expect(item?.querySelectorAll("[data-search-row]")).toHaveLength(1);
  });

  it("omits the directory for a root file and keeps truncation on the file row", async () => {
    vi.stubGlobal("fetch", () =>
      Promise.resolve(
        json({
          ...hit,
          results: [
            {
              path: "README.md",
              matches: 1,
              truncated: true,
              snippets: [{ text: "根上的命中", ranges: [[0, 1]] }],
            },
          ],
        }),
      ),
    );
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="根" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("README.md");
    const row = file.querySelector(".h-row");
    const warning = [...file.querySelectorAll("span")].find((el) => el.textContent === "仅索引了一部分");
    const badge = file.querySelector("span.border-split");
    expect(file).toHaveTextContent("README.md");
    expect(file).not.toHaveTextContent("docs");
    expect(warning?.parentElement).toBe(row);
    expect(warning?.className).toContain("min-w-0");
    expect(warning?.className).toContain("truncate");
    expect(warning?.style.flexShrink).toBe("1");
    expect(warning?.style.marginLeft).toBe("auto");
    expect(warning?.nextElementSibling).toBe(badge);
    expect((badge as HTMLElement).style.marginLeft).toBe("");
  });

  it("places truncation between the directory and the badge when a file has no snippets", async () => {
    vi.stubGlobal("fetch", () =>
      Promise.resolve(
        json({
          ...hit,
          results: [
            { path: "docs/sample.md", matches: 2, truncated: true, snippets: [] },
          ],
        }),
      ),
    );
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("docs/sample.md");
    const directory = [...file.querySelectorAll("span")].find((el) => el.textContent === "docs");
    const warning = [...file.querySelectorAll("span")].find((el) => el.textContent === "仅索引了一部分");
    const badge = file.querySelector("span.border-split");
    expect(directory?.nextElementSibling).toBe(warning);
    expect(warning?.nextElementSibling).toBe(badge);
    expect(directory?.style.marginLeft).toBe("auto");
    expect(warning?.style.marginLeft).toBe("");
    expect((badge as HTMLElement).style.marginLeft).toBe("");
    expect(warning?.className).toContain("min-w-0");
    expect(warning?.className).toContain("truncate");
    expect(warning?.style.flexShrink).toBe("1");
    expect(file.textContent).not.toContain(" · 仅索引了一部分");
    expect(file.querySelector(".mino-tree-lines")).toBeNull();
    expect(view.container.querySelector("[data-search-row] .mino-tree-lines")).toBeNull();
  });

  it("pins the match badge to the right when a root file is fully indexed", async () => {
    vi.stubGlobal("fetch", () =>
      Promise.resolve(
        json({
          ...hit,
          results: [
            {
              path: "README.md",
              matches: 1,
              truncated: false,
              snippets: [{ text: "根上的命中", ranges: [[0, 1]] }],
            },
          ],
        }),
      ),
    );
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={() => {}} focusToken={0} query="根" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("README.md");
    const badge = file.querySelector("span.border-split") as HTMLElement;
    expect(file).not.toHaveTextContent("仅索引了一部分");
    expect(badge.style.marginLeft).toBe("auto");
  });

  it("opens a snippet at its location", async () => {
    const onOpenSnippet = vi.fn();
    const onOpenPath = vi.fn();
    const loc = { line: 4, text: "全文搜索支持索引", ranges: [[0, 2]] as [number, number][] };
    vi.stubGlobal("fetch", async () => json({
      ...hit,
      results: [{
        path: "docs/sample.md",
        matches: 1,
        truncated: false,
        snippets: [{ text: "全文搜索支持索引", ranges: [[0, 2]], loc }],
      }],
    }));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    const snippet = await view.findByTitle("全文搜索支持索引");
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
    expect(onOpenSnippet).toHaveBeenCalledWith("docs/sample.md", loc);
    expect(onOpenPath).not.toHaveBeenCalled();
  });

  it("activates a snippet with Enter", async () => {
    const onOpenSnippet = vi.fn();
    const loc = { line: 4, text: "全文搜索支持索引", ranges: [[0, 2]] as [number, number][] };
    vi.stubGlobal("fetch", async () => json({
      ...hit,
      results: [{
        path: "docs/sample.md",
        matches: 1,
        truncated: false,
        snippets: [{ text: "全文搜索支持索引", ranges: [[0, 2]], loc }],
      }],
    }));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    const snippet = await view.findByTitle("全文搜索支持索引");
    snippet.focus();
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).keyboard("{Enter}");
    expect(onOpenSnippet).toHaveBeenCalledWith("docs/sample.md", loc);
  });

  it("opens a snippet without a location through onOpenPath", async () => {
    const onOpenSnippet = vi.fn();
    const onOpenPath = vi.fn();
    vi.stubGlobal("fetch", async () => json(hit));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    const snippet = await view.findByTitle("全文搜索支持索引");
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
    expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
    expect(onOpenSnippet).not.toHaveBeenCalled();
  });

  it("opens a file row without a locate request", async () => {
    const onOpenSnippet = vi.fn();
    const onOpenPath = vi.fn();
    vi.stubGlobal("fetch", async () => json(hit));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    const file = await view.findByTitle("docs/sample.md");
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(file);
    expect(onOpenPath).not.toHaveBeenCalled();
    expect(onOpenSnippet).not.toHaveBeenCalled();
    fireEvent.keyDown(file, { key: "Enter" });
    expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
    expect(onOpenSnippet).not.toHaveBeenCalled();
  });
});
