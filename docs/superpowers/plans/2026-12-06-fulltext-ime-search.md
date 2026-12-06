# 全文搜索组字上屏后再查询 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 中文输入法组字过程中不发全文查询，上屏后用输入框里的最终字符串查询，清空后再输入「你」仍能查到。

**Architecture:** 只改 `SearchPane`。组字开始时作废计时和在途请求，但不改已经显示的结果。组字结束时用 `event.currentTarget.value` 直接预约 250ms 的 `run`，不依赖 `query` 状态发生变化。索引、`GET /api/fulltext` 和切词不动。

**Tech Stack:** React 19、TypeScript、Vitest、Testing Library。文档断言用 `go test`。运行中的 mino 读 `internal/ui/dist`，所以最后要 `npm run build`。

**Spec:** `docs/superpowers/specs/2026-12-06-fulltext-ime-search-design.md`

## Global Constraints

- 不改倒排索引、bigram、短语或 `GET /api/fulltext` 的语义。
- 不让 `你h` 这类半截拼音命中正文。
- 组字期间仍更新受控输入，拼音要留在框里。
- 失焦时不补一次查询。
- 防抖仍是 250ms。回车在组字时不查询；组字结束后用输入框当前文字立即查。
- 组字开始时作废的请求不算失败：不显示「搜索失败，请重试」，也不清空已经显示的结果。
- `docs/search.md` 仍须包含 `GET /api/fulltext`、`fulltext_index`、`fulltext_max_file_bytes`、`fulltext_max_total_bytes`、`ranges`、`Ctrl`、`bigram`。
- 界面与文档文案用简体中文。

## File Structure

- `web/src/features/search/SearchPane.tsx` — 组字标志、作废在途请求、上屏后预约查询、回车读输入框的值。不新增导出。
- `web/src/features/search/SearchPane.test.tsx` — 受控渲染下的组字测试。
- `docs/search.md` — 补一句组字过程中不查询。
- `internal/ui/dist/` — `npm run build` 的产物，mino 实际提供给浏览器的文件。

---

### Task 1: 组字上屏后再查询

**Files:**
- Modify: `web/src/features/search/SearchPane.tsx`
- Test: `web/src/features/search/SearchPane.test.tsx`

**Interfaces:**
- Consumes: 现有 `SearchPane` props（`query: string`，`onQueryChange: (next: string) => void`）、`run(value: string)`、`DEBOUNCE_MS = 250`、`fetchFulltext`。
- Produces: 无新导出。组字结束后 250ms 调用 `run(value)`，`value` 是 `compositionend` 时 `event.currentTarget.value`。回车调用 `run(inputRef.current.value)`。

- [ ] **Step 1: Write the failing test**

在 `web/src/features/search/SearchPane.test.tsx` 把第一行 import 改成从 `react` 引入 `useState`，并从 `@testing-library/react` 引入 `act` 与 `fireEvent`：

```tsx
import { useState } from "react";
import { act, cleanup, fireEvent, render, waitFor } from "@testing-library/react";
```

在 `hit` 常量之后加上受控壳和取查询串的函数：

```tsx
function SearchHarness({ initialQuery }: { initialQuery: string }) {
  const [query, setQuery] = useState(initialQuery);
  return (
    <SearchPane
      enabled
      onEnable={() => {}}
      onOpenPath={() => {}}
      focusToken={0}
      query={query}
      onQueryChange={setQuery}
    />
  );
}

function queryOf(url: string) {
  return new URL(url, "http://localhost").searchParams.get("q");
}
```

在 `describe("SearchPane")` 末尾、文件结束前加入这五个测试：

```tsx
it("searches the committed Chinese string after composition", async () => {
  const calls: string[] = [];
  vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
    calls.push(String(input));
    return Promise.resolve(json(hit));
  });

  const view = render(<SearchHarness initialQuery="你" />);
  await vi.advanceTimersByTimeAsync(300);
  expect(await view.findByText("docs/sample.md")).toBeTruthy();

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
  expect(await view.findByText("docs/sample.md")).toBeTruthy();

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
  expect(view.getByText("docs/sample.md")).toBeTruthy();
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
  expect(await view.findByText("docs/sample.md")).toBeTruthy();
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
  expect(calls.map(queryOf)).toEqual(["你", "你好"]);
});
```

组字中的 `onChange` 必须走 `fireEvent.input`，不要走 `fireEvent.change`。`change` 在 Testing Library 里是普通 `Event`，`isComposing` 会被丢掉。`input` 是 `InputEvent`，`isComposing: true` 会传到 `nativeEvent.isComposing`。

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`

Expected: FAIL。五个新测试失败；已有的四个 `SearchPane` 测试仍然通过。失败点是调用列表里没有 `你好`，或者组字开始后空响应把 `docs/sample.md` 换成了「没有匹配的内容」，或者组字期间多出了 `你h`。

- [ ] **Step 3: Write minimal implementation**

在 `web/src/features/search/SearchPane.tsx` 的 `run` 回调之后加上两个函数。它们闭包捕获当前渲染的 `run`。

```tsx
const cancelPending = () => {
  if (timerRef.current) {
    clearTimeout(timerRef.current);
    timerRef.current = null;
  }
  requestId.current += 1;
  abortRef.current?.abort();
  abortRef.current = null;
};

const schedule = (value: string) => {
  if (timerRef.current) {
    clearTimeout(timerRef.current);
    timerRef.current = null;
  }
  timerRef.current = setTimeout(() => run(value), DEBOUNCE_MS);
};
```

把预约查询的 effect 换成：

```tsx
useEffect(() => {
  if (!enabled || composingRef.current) return;
  timerRef.current = setTimeout(() => run(query), DEBOUNCE_MS);
  return () => {
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = null;
  };
}, [enabled, query, refreshToken, run]);
```

把每秒刷新的 effect 换成：

```tsx
useEffect(() => {
  if (!enabled || !response?.building) return;
  const handle = setInterval(() => {
    if (composingRef.current) return;
    run(query);
  }, 1000);
  return () => clearInterval(handle);
}, [enabled, query, response?.building, run]);
```

把输入框上的四个处理函数换成：

```tsx
onCompositionStart={() => {
  composingRef.current = true;
  cancelPending();
}}
onCompositionEnd={(event) => {
  composingRef.current = false;
  const value = event.currentTarget.value;
  onQueryChange(value);
  schedule(value);
}}
onChange={(event) => {
  if (!event.nativeEvent.isComposing) composingRef.current = false;
  onQueryChange(event.target.value);
}}
onKeyDown={(event) => {
  if (event.nativeEvent.isComposing) return;
  if (event.key === "Enter") {
    event.preventDefault();
    run(inputRef.current?.value ?? query);
  } else if (event.key === "ArrowDown") {
    event.preventDefault();
    listRef.current?.querySelector<HTMLButtonElement>("[data-search-row]")?.focus();
  }
}}
```

`cancelPending` 只递增请求序号并中止旧请求，不调用 `setResponse`，也不把 `failed` 设为 true。`compositionend` 的计时回调必须调用 `run(value)`，`value` 来自当时的 `event.currentTarget.value`。若这次 `onQueryChange` 让 `query` 变了，上面的 effect 会在预约前清掉已有计时再预约一次，最终一次请求。若 `query` 没变，effect 不重跑，`schedule` 的计时负责查询。

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`

Expected: PASS。该文件里的全部测试通过，包括原来的四个。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/search/SearchPane.tsx web/src/features/search/SearchPane.test.tsx
git commit -m "$(cat <<'EOF'
fix(web): search after IME composition commits

Uncommitted pinyin was clearing hits, and the committed Chinese string was never searched.
EOF
)"
```

---

### Task 2: 文档说明组字期间不查询

**Files:**
- Modify: `docs/search.md:34`
- Test: `internal/cli/docs_test.go`（`TestSearchDocsDescribeTheIndex`）

**Interfaces:**
- Consumes: 无。
- Produces: `docs/search.md` 中紧接在 250ms 那句后面的一句说明。

- [ ] **Step 1: Write the failing test**

在 `internal/cli/docs_test.go` 的 `TestSearchDocsDescribeTheIndex` 里，把 `want` 列表加上这一项：

```go
"中文输入法组字过程中不查询",
```

放在现有的 `"bigram"` 后面，列表变成：

```go
for _, want := range []string{
    "GET /api/fulltext", "fulltext_index", "fulltext_max_file_bytes",
    "fulltext_max_total_bytes", "ranges", "Ctrl", "bigram",
    "中文输入法组字过程中不查询",
} {
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/cli/ -run TestSearchDocsDescribeTheIndex -count=1`

Expected: FAIL，输出包含 `docs/search.md missing "中文输入法组字过程中不查询"`。

- [ ] **Step 3: Update the sentence**

把 `docs/search.md` 里这一句：

```markdown
输入后 250ms 自动查询，`Enter` 立即查询。结果按文件分组，每组显示匹配数与最多 5 条带高亮的上下文行。点击文件行展开或收起，点击上下文行打开该文件。
```

换成：

```markdown
输入后 250ms 自动查询，`Enter` 立即查询。中文输入法组字过程中不查询，上屏后 250ms 自动查询，不需要按回车。结果按文件分组，每组显示匹配数与最多 5 条带高亮的上下文行。点击文件行展开或收起，点击上下文行打开该文件。
```

保留该文件里的 `GET /api/fulltext`、`fulltext_index`、`fulltext_max_file_bytes`、`fulltext_max_total_bytes`、`ranges`、`Ctrl`、`bigram`。

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/cli/ -run TestSearchDocsDescribeTheIndex -count=1`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add docs/search.md internal/cli/docs_test.go
git commit -m "$(cat <<'EOF'
docs: note that fulltext search waits for IME commit

The search box ignores pinyin and queries the string once composition ends.
EOF
)"
```

---

### Task 3: 把修改写进内嵌界面

**Files:**
- Modify: `internal/ui/dist/`（`npm run build` 生成，不要手改）
- Test: `internal/server/server_test.go` 里的 `TestEmbeddedHTMLAssetRefsExist`

**Interfaces:**
- Consumes: Task 1 已提交的 `SearchPane.tsx`。
- Produces: `internal/ui/dist` 里可被 `go:embed` 读到的新界面。

- [ ] **Step 1: Rebuild the embedded UI**

Run: `cd web && npm run build`

Expected: 命令退出码为 0，产物写到 `internal/ui/dist/`。

- [ ] **Step 2: Run test to verify the embed still loads**

Run: `go test ./internal/server/ -run TestEmbeddedHTMLAssetRefsExist -count=1`

Expected: PASS。

- [ ] **Step 3: Commit**

```bash
git add internal/ui/dist
git commit -m "$(cat <<'EOF'
build(web): embed the IME search fix

The running server serves internal/ui/dist, so the composition fix has to be rebuilt into it.
EOF
)"
```
