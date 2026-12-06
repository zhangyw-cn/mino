# 搜索面板与设置分组 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 搜索结果以文件名和目录分层显示，展开后用资源管理器的 L 形线连接片段；设置页把相关联的字段收进与模型块相同的卡片。

**Architecture:** `splitSearchPath` 只拆路径。`TreeLines` 从资源管理器抽出，搜索片段复用它，资源管理器的几何不变。设置分组是 `SettingsGroup`，单字段卡片的标题就是控件的可访问名称。查询、保存请求和配置键不动。

**Tech Stack:** React 19、TypeScript、Tailwind 4、Vitest、Testing Library。文档断言用 `go test`。运行中的 mino 读 `internal/ui/dist`，所以最后要 `npm run build`。

**Spec:** `docs/superpowers/specs/2026-12-06-search-settings-ui-design.md`

## Global Constraints

- 不改 `GET /api/fulltext`、配置键、保存请求体、生效时机、状态句和字段说明。
- 不改 `docs/config.md` 与 `docs/config-ui.md`。
- 不做包含、排除、文件类型筛选或替换。
- 不给行号，也不滚动到预览里的对应位置。
- 不新增强调色、箭头，或可折叠的设置分组。
- 颜色只用现有 token。搜索框高 30px（`h-settings`），圆角 `rounded-control`，边框 `border-line`，底 `bg-canvas`，图标 14px，左右距侧栏 8px。
- 文件行左缘 8px，图标 16px，图标到文字 4px。目录和摘要左缘 28px。片段行高 22px，文字从 24px 开始。树线 x = 16，`bg-split`，类名 `mino-tree-lines`。
- 徽章只写 `matches`，`text-caption`、`border-split`、`bg-subtle`、`rounded-icon`，左右内边距 6px，不撑高第一行。
- 结果默认展开。收起且有片段时，文件行内显示第一条片段；展开后这一行不渲染。
- 卡片圆角 8px、`border-split`、`bg-subtle`、内边距 12px。标题 `text-body`、semibold。一项内部是标签到控件 8px、控件到说明 4px。多项卡片标题到第一项 12px，项与项 12px。分组之间、连接卡片到「模型」、卡片到保存区是 20px。模型卡片之间仍是 12px。
- 忽略规则、预览宽度、全文搜索各自只有一处可见标题，并且该标题是控件的可访问名称。全文搜索的标题在左、原生复选框在右。
- `docs/search.md` 仍须包含 `GET /api/fulltext`、`fulltext_index`、`fulltext_max_file_bytes`、`fulltext_max_total_bytes`、`ranges`、`Ctrl`、`bigram`、`中文输入法组字过程中不查询`。
- 界面与文档文案用简体中文。

## File Structure

- `web/src/lib/fulltext.ts` — 新增 `splitSearchPath`。不改查询响应的解析。
- `web/src/lib/fulltext.test.ts` — 路径拆分的三个例子。
- `web/src/components/TreeLines.tsx` — 从资源管理器原样抽出的树线。只负责按深度画线。
- `web/src/features/explorer/ExplorerTree.tsx` — 改为引用 `TreeLines`。行高、缩进和点击行为不改。
- `web/src/features/search/SearchPane.tsx` — 搜索框、文件行、片段行。查询和键盘逻辑不改。
- `web/src/features/search/SearchPane.test.tsx` — 文件名、目录、徽章、收起摘要、树线、截断说明。
- `web/src/features/settings/SettingsGroup.tsx` — 分组卡片。不管保存。
- `web/src/features/settings/SettingsField.tsx` — 增加 `omitLabel`，给单字段卡片去掉重复标签。
- `web/src/features/settings/SettingsDetail.tsx` — 预览和工作区的三张卡片。
- `web/src/features/settings/ModelSettings.tsx` — 「连接」卡片。模型列表保持原样。
- `web/src/features/settings/SettingsSession.test.tsx` — 卡片标题和可访问名称。
- `docs/search.md` — 补结果行的样子。
- `internal/cli/docs_test.go` — 锁住新句子。
- `internal/ui/dist/` — `npm run build` 的产物。

---

### Task 1: 拆分搜索路径

**Files:**
- Modify: `web/src/lib/fulltext.ts`
- Test: `web/src/lib/fulltext.test.ts`

**Interfaces:**
- Consumes: 无。
- Produces: `splitSearchPath(path: string): { name: string; directory: string }`。最后一个 `/` 之后是 `name`，之前是 `directory`。没有 `/` 时 `directory` 为 `""`。

- [ ] **Step 1: Write the failing test**

在 `web/src/lib/fulltext.test.ts` 的 import 里加上 `splitSearchPath`，并在文件末尾加：

```ts
describe("splitSearchPath", () => {
  it("splits a nested path, a one-level path, and a root file", () => {
    expect(splitSearchPath("docs/a/sample.md")).toEqual({
      name: "sample.md",
      directory: "docs/a",
    });
    expect(splitSearchPath("docs/sample.md")).toEqual({
      name: "sample.md",
      directory: "docs",
    });
    expect(splitSearchPath("sample.md")).toEqual({ name: "sample.md", directory: "" });
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/lib/fulltext.test.ts -t splitSearchPath`

Expected: FAIL，`splitSearchPath` 未从 `./fulltext` 导出。

- [ ] **Step 3: Write minimal implementation**

在 `web/src/lib/fulltext.ts` 的 `formatResultSummary` 之前加上：

```ts
export function splitSearchPath(path: string): { name: string; directory: string } {
  const slash = path.lastIndexOf("/");
  if (slash < 0) return { name: path, directory: "" };
  return { name: path.slice(slash + 1), directory: path.slice(0, slash) };
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/lib/fulltext.test.ts`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/fulltext.ts web/src/lib/fulltext.test.ts
git commit -m "$(cat <<'EOF'
feat(web): split search result paths into name and directory

EOF
)"
```

---

### Task 2: 抽出树线

**Files:**
- Create: `web/src/components/TreeLines.tsx`
- Modify: `web/src/features/explorer/ExplorerTree.tsx`
- Test: `web/src/features/explorer/ExplorerTree.test.tsx`（已有，不改断言）

**Interfaces:**
- Consumes: 无。
- Produces: `TreeLines({ depth, isLast, ancestorLastFlags, showFolderStub }: { depth: number; isLast: boolean; ancestorLastFlags: boolean[]; showFolderStub: boolean })`。类名 `mino-tree-lines`，颜色 `bg-split`。`depth === 0` 且 `showFolderStub` 为假时返回 `null`。

- [ ] **Step 1: Run the existing tree tests**

Run: `cd web && npx vitest run src/features/explorer/ExplorerTree.test.tsx`

Expected: PASS。这是抽取前的基线。

- [ ] **Step 2: Move TreeLines out of ExplorerTree**

新建 `web/src/components/TreeLines.tsx`，内容就是现在 `ExplorerTree.tsx` 里的 `TreeLines` 函数，改成具名导出。几何、类名和 `bg-split` 一个数都不要改：

```tsx
import { type ReactNode } from "react";

export function TreeLines({
  depth,
  isLast,
  ancestorLastFlags,
  showFolderStub,
}: {
  depth: number;
  isLast: boolean;
  ancestorLastFlags: boolean[];
  showFolderStub: boolean;
}) {
  const segments: ReactNode[] = [];

  for (let i = 0; i < depth - 1; i++) {
    if (!ancestorLastFlags[i]) {
      segments.push(
        <span
          key={`a-${i}`}
          className="absolute inset-y-0 w-px bg-split"
          style={{ left: 16 + i * 16 }}
        />,
      );
    }
  }

  if (depth > 0) {
    const x = 16 + (depth - 1) * 16;
    segments.push(
      <span key="l-v-top" className="absolute w-px bg-split" style={{ left: x, top: 0, height: 11 }} />,
    );
    segments.push(
      <span key="l-h" className="absolute h-px bg-split" style={{ left: x, top: 11, width: 8 }} />,
    );
    if (!isLast) {
      segments.push(
        <span key="l-v-bot" className="absolute w-px bg-split" style={{ left: x, top: 11, bottom: 0 }} />,
      );
    }
  }

  if (showFolderStub) {
    const x = 16 + depth * 16;
    segments.push(
      <span key="stub" className="absolute w-px bg-split" style={{ left: x, top: 19, bottom: 0 }} />,
    );
  }

  if (segments.length === 0) return null;
  return (
    <span className="mino-tree-lines pointer-events-none absolute inset-y-0 left-0" aria-hidden>
      {segments}
    </span>
  );
}
```

`ExplorerTree.tsx` 删掉本地的 `TreeLines` 函数和不再使用的 `ReactNode` 导入，改为：

```tsx
import { Icon, fileIconName, type IconName } from "../../components/Icon";
import { TreeLines } from "../../components/TreeLines";
import type { TreeNode } from "../../lib/api";
```

两处 `<TreeLines ... />` 的调用保持原样。

- [ ] **Step 3: Run test to verify it still passes**

Run: `cd web && npx vitest run src/features/explorer/ExplorerTree.test.tsx`

Expected: PASS。`renders token row height and split-colored tree lines` 仍找到 `.mino-tree-lines span`，且类名含 `bg-split`。

- [ ] **Step 4: Commit**

```bash
git add web/src/components/TreeLines.tsx web/src/features/explorer/ExplorerTree.tsx
git commit -m "$(cat <<'EOF'
refactor(web): share explorer tree lines

EOF
)"
```

---

### Task 3: 搜索结果行

**Files:**
- Modify: `web/src/features/search/SearchPane.tsx`
- Modify: `web/src/features/search/SearchPane.test.tsx`
- Modify: `docs/search.md`
- Modify: `internal/cli/docs_test.go`
- Test: `web/src/features/search/SearchPane.test.tsx`

**Interfaces:**
- Consumes: `splitSearchPath(path: string): { name: string; directory: string }`；`TreeLines` 的四个参数。
- Produces: 无新导出。文件按钮的 `title` 仍是完整路径。片段按钮的 `title` 仍是片段全文。默认展开。

- [ ] **Step 1: Write the failing test**

在 `SearchPane.test.tsx` 里，只改这四行可见文本查询，把 `"docs/sample.md"` 改成 `"sample.md"`：两处 `findByText("docs/sample.md")` 在组字测试里，一处 `getByText("docs/sample.md")` 在作废在途响应的测试里，还有一处 `findByText("docs/sample.md")` 在停止轮询的测试里。不要全局替换。`hit.path` 和 `toHaveBeenCalledWith("docs/sample.md")` 保持不动。

在 `describe("SearchPane")` 末尾加上：

```tsx
it("shows the file name, directory, and match badge", async () => {
  vi.stubGlobal("fetch", () => Promise.resolve(json(hit)));
  const view = render(
    <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  await vi.advanceTimersByTimeAsync(300);
  const file = await view.findByTitle("docs/sample.md");
  expect(file).toHaveTextContent("sample.md");
  expect(file).toHaveTextContent("docs");
  expect(file.querySelector("span.border-split")).toHaveTextContent("3");
  expect(view.getByRole("searchbox").parentElement?.className).toContain("border-line");
  expect(view.getByRole("searchbox").parentElement?.className).toContain("bg-canvas");
  expect(view.getByRole("searchbox").parentElement?.className).toContain("h-settings");
});

it("draws tree lines on snippets and moves the summary into the file row when collapsed", async () => {
  vi.stubGlobal("fetch", () => Promise.resolve(json(hit)));
  const view = render(
    <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  await vi.advanceTimersByTimeAsync(300);
  const file = await view.findByTitle("docs/sample.md");
  const snippet = view.getByTitle("全文搜索支持索引");
  expect(file).not.toHaveTextContent("全文搜索支持索引");
  expect(snippet.querySelector(".mino-tree-lines")).not.toBeNull();

  await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(file);
  expect(view.queryByTitle("全文搜索支持索引")).toBeNull();
  expect(file).toHaveTextContent("全文搜索支持索引");
  expect(file.querySelector(".mino-tree-lines")).toBeNull();
});

it("omits the directory for a root file and shows truncation on its own line", async () => {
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
    <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="根" onQueryChange={() => {}} />,
  );
  await vi.advanceTimersByTimeAsync(300);
  const file = await view.findByTitle("README.md");
  expect(file).toHaveTextContent("README.md");
  expect(file).toHaveTextContent("仅索引了一部分");
  expect(file).not.toHaveTextContent("docs");
});

it("appends truncation to the directory and draws no lines when a file has no snippets", async () => {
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
    <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  await vi.advanceTimersByTimeAsync(300);
  const file = await view.findByTitle("docs/sample.md");
  expect(file).toHaveTextContent("docs · 仅索引了一部分");
  expect(file.querySelector(".mino-tree-lines")).toBeNull();
  expect(view.container.querySelector("[data-search-row] .mino-tree-lines")).toBeNull();
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx -t "file name, directory"`

Expected: FAIL。现有文件行的可见文字是整条路径，徽章和带边框的搜索框还不存在。

- [ ] **Step 3: Write the search row**

`SearchPane.tsx` 增加导入：

```tsx
import { splitSearchPath } from "../../lib/fulltext";
import { TreeLines } from "../../components/TreeLines";
```

用下面的 `FileRow` 替换现在的 `FileRow`。`SnippetLine` 和组件上方的查询逻辑不动。

```tsx
function FileRow({
  file,
  expanded,
  onToggle,
  onOpen,
}: {
  file: SearchFileResult;
  expanded: boolean;
  onToggle: () => void;
  onOpen: () => void;
}) {
  const { name, directory } = splitSearchPath(file.path);
  const summary = file.snippets[0];
  const note =
    directory && file.truncated
      ? `${directory} · 仅索引了一部分`
      : directory || (file.truncated ? "仅索引了一部分" : "");
  return (
    <li>
      <button
        type="button"
        aria-expanded={expanded}
        data-search-row=""
        title={file.path}
        className="mino-list-row relative flex w-full flex-col items-stretch text-left text-body text-fg"
        onClick={onToggle}
      >
        <TreeLines
          depth={0}
          isLast
          ancestorLastFlags={[]}
          showFolderStub={expanded && file.snippets.length > 0}
        />
        <span className="flex h-row items-center gap-1 pr-2" style={{ paddingLeft: 8 }}>
          <Icon name={fileIconName(file.path)} size={16} />
          <span className="min-w-0 truncate">{name}</span>
          <span className="ml-auto shrink-0 rounded-icon border border-split bg-subtle px-1.5 text-caption text-muted">
            {file.matches}
          </span>
        </span>
        {note ? (
          <span className="truncate pr-2 text-caption text-muted" style={{ paddingLeft: 28 }}>
            {note}
          </span>
        ) : null}
        {!expanded && summary ? (
          <span className="truncate pr-2 text-ui text-muted" style={{ paddingLeft: 28 }}>
            <SnippetLine text={summary.text} ranges={summary.ranges} />
          </span>
        ) : null}
      </button>
      {expanded ? (
        <ul>
          {file.snippets.map((snippet, index) => (
            <li key={index}>
              <button
                type="button"
                data-search-row=""
                title={snippet.text}
                className="mino-list-row relative flex h-row w-full items-center truncate pr-2 text-left text-ui text-muted"
                style={{ paddingLeft: 24 }}
                onClick={onOpen}
              >
                <TreeLines
                  depth={1}
                  isLast={index === file.snippets.length - 1}
                  ancestorLastFlags={[]}
                  showFolderStub={false}
                />
                <span className="truncate">
                  <SnippetLine text={snippet.text} ranges={snippet.ranges} />
                </span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </li>
  );
}
```

把搜索框那一层换成带边框的 30px 输入条。状态句和下面的结果列表不动：

```tsx
<div className="px-2 py-1">
  <div className="flex h-settings items-center gap-1.5 rounded-control border border-line bg-canvas px-2.5">
    <Icon name="search" size={14} className="shrink-0 text-muted" />
    <input
      ref={inputRef}
      type="search"
      role="searchbox"
      aria-label="搜索内容"
      placeholder="在工作区里搜索"
      autoComplete="off"
      className="min-w-0 flex-1 bg-transparent text-body text-fg outline-none placeholder:text-muted"
      value={query}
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
        const native = event.nativeEvent;
        if (!("isComposing" in native && native.isComposing)) composingRef.current = false;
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
    />
  </div>
</div>
```

索引关闭时的说明和「在设置里开启」保持现在的标记，不包进卡片。

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx src/features/explorer/ExplorerTree.test.tsx`

Expected: PASS。组字、防抖、失败状态句和点击片段打开文件的旧测试仍通过。

- [ ] **Step 5: Commit the search pane**

```bash
git add web/src/features/search/SearchPane.tsx web/src/features/search/SearchPane.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): show search hits as a file tree

EOF
)"
```

- [ ] **Step 6: Write the failing doc test**

在 `internal/cli/docs_test.go` 的 `TestSearchDocsDescribeTheIndex` 列表里追加两个字符串，原有八个保留：

```go
"所在目录为辅", "L 形线",
```

- [ ] **Step 7: Run test to verify it fails**

Run: `go test ./internal/cli/ -run TestSearchDocsDescribeTheIndex -count=1`

Expected: FAIL，输出包含 `docs/search.md missing "所在目录为辅"`。

- [ ] **Step 8: Update the search doc**

把 `docs/search.md`「查询」末尾这一段：

```markdown
输入后 250ms 自动查询，`Enter` 立即查询。中文输入法组字过程中不查询，上屏后 250ms 自动查询，不需要按回车。结果按文件分组，每组显示匹配数与最多 5 条带高亮的上下文行。点击文件行展开或收起，点击上下文行打开该文件。
```

换成：

```markdown
输入后 250ms 自动查询，`Enter` 立即查询。中文输入法组字过程中不查询，上屏后 250ms 自动查询，不需要按回车。结果按文件分组。每一行以文件名为主、所在目录为辅，并显示匹配数。收起时文件行里有第一条片段；展开后片段用 L 形线连在文件图标下方。每组最多 5 条带高亮的上下文行。点击文件行展开或收起，点击上下文行打开该文件。
```

快捷键一节里「`Enter` 打开当前文件」保持不动。

- [ ] **Step 9: Run test to verify it passes**

Run: `go test ./internal/cli/ -run TestSearchDocsDescribeTheIndex -count=1`

Expected: PASS。

- [ ] **Step 10: Commit the doc**

```bash
git add docs/search.md internal/cli/docs_test.go
git commit -m "$(cat <<'EOF'
docs: describe the search result rows

EOF
)"
```

---

### Task 4: 设置分组卡片

**Files:**
- Create: `web/src/features/settings/SettingsGroup.tsx`
- Modify: `web/src/features/settings/SettingsField.tsx`
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/features/settings/ModelSettings.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`

**Interfaces:**
- Consumes: `useSettingsSession()` 的现有字段和保存函数。`SettingsField` 现有的 `label`、`caption`、`labelId`、`error`、`after`。
- Produces: `SettingsGroup`，参数为 `title: string`、可选 `titleId?: string`、`htmlFor?: string`、`density?: "heading" | "label" | "toggle"`、`aside?: ReactNode`、`children`。`heading` 的内容区是 `mt-3`，`label` 是 `mt-2`，`toggle` 是 `mt-1`。有 `htmlFor` 时标题是 `<label>`，否则是 `<div>`。`SettingsField` 增加 `omitLabel?: boolean`；为真时不渲染标签，仍渲染说明和 `role="alert"`。

- [ ] **Step 1: Write the failing test**

在 `SettingsSession.test.tsx` 的 `describe("SettingsSession")` 末尾加：

```tsx
it("groups related settings into cards without repeating single-field titles", async () => {
  const user = userEvent.setup();
  const view = render(<SessionTree />);

  expect(view.getAllByText("预览宽度")).toHaveLength(1);
  expect(view.getByRole("radiogroup", { name: "预览宽度" })).toBeTruthy();
  const previewCard = view.getByText("预览宽度").closest("section");
  expect(previewCard?.className).toContain("rounded-[8px]");
  expect(previewCard?.className).toContain("border-split");
  expect(previewCard?.className).toContain("bg-subtle");
  expect(previewCard?.className).toContain("p-3");

  await user.click(view.getByRole("button", { name: "工作区" }));
  expect(view.getByText("服务")).toBeTruthy();
  expect(view.getAllByText("忽略规则")).toHaveLength(1);
  expect(view.getAllByText("全文搜索")).toHaveLength(1);
  expect(view.getByRole("textbox", { name: "忽略规则" })).toBeTruthy();
  expect(view.getByRole("checkbox", { name: "全文搜索" })).toBeTruthy();
  expect(view.getByRole("textbox", { name: "名称" })).toBeTruthy();
  expect(view.getByRole("textbox", { name: "端口" })).toBeTruthy();
  expect(view.getByRole("textbox", { name: "监听地址" })).toBeTruthy();
  const service = view.getByText("服务").closest("section");
  expect(service?.className).toContain("bg-subtle");
  expect(service?.className).toContain("p-3");

  await user.click(view.getByRole("button", { name: "模型" }));
  const connection = view.getByText("连接").closest("section");
  expect(connection?.className).toContain("rounded-[8px]");
  expect(connection?.className).toContain("border-split");
  expect(view.getByRole("textbox", { name: "显示名" })).toBeTruthy();
  expect(view.getByText("每条包含模型 ID 和显示名。对话使用标为默认的那一条。")).toBeTruthy();
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx -t "groups related settings"`

Expected: FAIL。`getAllByText("预览宽度")` 的长度不是 1，或找不到 `closest("section")`。工作区还没有「服务」。

- [ ] **Step 3: Add SettingsGroup and omitLabel**

新建 `web/src/features/settings/SettingsGroup.tsx`：

```tsx
import type { ReactNode } from "react";

export type SettingsGroupDensity = "heading" | "label" | "toggle";

const contentGap: Record<SettingsGroupDensity, string> = {
  heading: "mt-3",
  label: "mt-2",
  toggle: "mt-1",
};

export function SettingsGroup({
  title,
  titleId,
  htmlFor,
  density = "heading",
  aside,
  children,
}: {
  title: string;
  titleId?: string;
  htmlFor?: string;
  density?: SettingsGroupDensity;
  aside?: ReactNode;
  children: ReactNode;
}) {
  const className = "text-body font-semibold text-fg";
  const heading = htmlFor ? (
    <label id={titleId} htmlFor={htmlFor} className={className}>
      {title}
    </label>
  ) : (
    <div id={titleId} className={className}>
      {title}
    </div>
  );
  return (
    <section className="rounded-[8px] border border-split bg-subtle p-3">
      <div className="flex items-center justify-between gap-2">{heading}{aside}</div>
      <div className={contentGap[density]}>{children}</div>
    </section>
  );
}
```

`SettingsField.tsx` 的 props 增加 `omitLabel?: boolean`。渲染改成：有 `omitLabel` 时直接渲染 `children`；否则保持现在的 `labelId` 分支和 `<label>` 分支。说明、`role="alert"` 和 `after` 仍在控件下面。

```tsx
export type SettingsFieldProps = {
  label: string;
  caption: string;
  children: ReactNode;
  error?: string | null;
  labelId?: string;
  after?: ReactNode;
  omitLabel?: boolean;
};

export function SettingsField({
  label,
  caption,
  children,
  error,
  labelId,
  after,
  omitLabel = false,
}: SettingsFieldProps) {
  return (
    <div className="flex flex-col">
      {omitLabel ? (
        children
      ) : labelId ? (
        <>
          <span id={labelId} className="text-body text-fg">
            {label}
          </span>
          <div className="mt-2">{children}</div>
        </>
      ) : (
        <label className="flex flex-col gap-2 text-body text-fg">
          {label}
          {children}
        </label>
      )}
      <p className="mt-1 text-caption text-muted">{caption}</p>
      {error ? <p role="alert">{error}</p> : null}
      {after}
    </div>
  );
}
```

- [ ] **Step 4: Group the preview and workspace fields**

`SettingsDetail.tsx` 导入 `SettingsGroup`。预览分支换成一张卡片。`previewWidthLabelId` 仍传给分段控件的 `aria-labelledby`。说明和 `widthError` 不变：

```tsx
<SettingsGroup title="预览宽度" titleId={previewWidthLabelId} density="label">
  <SettingsField omitLabel label="预览宽度" caption="立刻用于所有 Markdown 文件。" error={widthError}>
    <div
      role="radiogroup"
      aria-labelledby={previewWidthLabelId}
      className="flex h-settings w-fit overflow-hidden rounded-control border border-line"
    >
      {WIDTHS.map((mode) => (
        <label
          key={mode}
          className={`mino-segment flex items-center border-r border-line px-2 last:border-r-0 ${
            previewWidth === mode ? "mino-selected" : ""
          }`}
        >
          <input
            className="sr-only"
            type="radio"
            name="preview-width"
            value={mode}
            checked={previewWidth === mode}
            onChange={() => onPreviewWidthChange(mode)}
          />
          {WIDTH_LABELS[mode]}
        </label>
      ))}
    </div>
  </SettingsField>
</SettingsGroup>
```

工作区表单仍是 `className="flex flex-col gap-5 text-fg"`，提交仍调用 `session.save()`。表单内容换成三张卡片，保存区留在卡片外：

```tsx
<SettingsGroup title="服务">
  <div className="flex flex-col gap-3">
    <SettingsField label="名称" caption="命令中心里显示的工作区名。重启 mino 后生效。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.name}
        disabled={session.saving}
        onChange={(event) => session.editName(event.target.value)}
      />
    </SettingsField>
    <SettingsField label="端口" caption="0 到 65535。0 表示启动时自选。重启 mino 后生效。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.port}
        inputMode="numeric"
        disabled={session.saving}
        onChange={(event) => session.editPort(event.target.value)}
      />
    </SettingsField>
    <SettingsField label="监听地址" caption="非本机地址会把工作台暴露到网络上。重启 mino 后生效。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.host}
        disabled={session.saving}
        onChange={(event) => session.editHost(event.target.value)}
      />
    </SettingsField>
  </div>
</SettingsGroup>
<SettingsGroup title="忽略规则" htmlFor="ignore-rules" density="label">
  <SettingsField omitLabel label="忽略规则" caption="每行一条 glob。空行会丢掉。重启 mino 后生效。">
    <textarea
      id="ignore-rules"
      rows={6}
      className="w-full rounded-control border border-line bg-canvas px-2.5 py-1"
      value={session.ignoreText}
      disabled={session.saving}
      onChange={(event) => session.editIgnore(event.target.value)}
    />
  </SettingsField>
</SettingsGroup>
<SettingsGroup
  title="全文搜索"
  htmlFor="fulltext-index"
  density="toggle"
  aside={
    <input
      id="fulltext-index"
      data-field="fulltext-index"
      type="checkbox"
      className="size-4"
      checked={session.fulltextIndex}
      disabled={session.saving}
      onChange={(event) => session.editFulltextIndex(event.target.checked)}
    />
  }
>
  <p className="text-caption text-muted">
    为 HTML 与 Markdown 建立内容索引，供左侧搜索视图使用。保存后立即生效，无需重启。
  </p>
  <div className="mt-3 flex flex-col gap-3">
    <SettingsField label="单文件上限" caption="超过这个大小的文件只索引前一段。保存后立即生效。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.fulltextMaxFileBytes}
        inputMode="numeric"
        disabled={session.saving}
        onChange={(event) => session.editFulltextMaxFileBytes(event.target.value)}
      />
    </SettingsField>
    <SettingsField label="总量上限" caption="索引文本的累计上限。保存后立即生效。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.fulltextMaxTotalBytes}
        inputMode="numeric"
        disabled={session.saving}
        onChange={(event) => session.editFulltextMaxTotalBytes(event.target.value)}
      />
    </SettingsField>
  </div>
</SettingsGroup>
<div className="flex flex-col gap-1">
  <button
    type="submit"
    className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
    disabled={session.saving}
  >
    保存
  </button>
  <p role="status" className="text-caption text-muted">
    {session.status}
  </p>
</div>
```

加载失败时的「重试」仍留在卡片外面，不要放进 `SettingsGroup`。焦点效果仍查询 `[data-field="fulltext-index"]`。

- [ ] **Step 5: Group the model connection**

`ModelSettings.tsx` 导入 `SettingsGroup`。表单仍是 `gap-5`。把显示名、API 地址、协议、API 密钥这四项放进一张「连接」卡片；「模型」小标题、模型块、`gap-3`、添加按钮和说明原样留在卡片外：

```tsx
<SettingsGroup title="连接">
  <div className="flex flex-col gap-3">
    <SettingsField label="显示名" caption="这套连接在设置里的名字。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.displayName}
        disabled={session.modelSaving}
        onChange={(event) => session.editDisplayName(event.target.value)}
      />
    </SettingsField>
    <SettingsField label="API 地址" caption="OpenAI 兼容填到 /v1。Anthropic 填源站根。">
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        value={session.baseUrl}
        disabled={session.modelSaving}
        onChange={(event) => session.editBaseUrl(event.target.value)}
      />
    </SettingsField>
    <SettingsField
      label="协议"
      labelId={protocolLabelId}
      caption="OpenAI 走 Chat Completions。Anthropic 走 Messages。"
    >
      <div
        role="radiogroup"
        aria-labelledby={protocolLabelId}
        className="flex h-settings w-fit overflow-hidden rounded-control border border-line"
      >
        {PROTOCOLS.map((item) => (
          <label
            key={item.value}
            className={`mino-segment flex items-center border-r border-line px-2 last:border-r-0 ${
              session.protocol === item.value ? "mino-selected" : ""
            }`}
          >
            <input
              className="sr-only"
              type="radio"
              name="llm-protocol"
              value={item.value}
              checked={session.protocol === item.value}
              disabled={session.modelSaving}
              onChange={() => session.editProtocol(item.value)}
            />
            {item.label}
          </label>
        ))}
      </div>
    </SettingsField>
    <SettingsField
      label="API 密钥"
      caption="只写在本机。留空表示不修改。"
      after={
        <>
          <p className="mt-1 text-caption text-muted">{line}</p>
          {line === "已填写" ? (
            <button
              type="button"
              className="mino-chrome-button mt-2 h-settings w-fit rounded-control border border-line px-2.5"
              disabled={session.modelSaving}
              onClick={session.clearStoredKey}
            >
              清除密钥
            </button>
          ) : null}
        </>
      }
    >
      <input
        className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
        type="password"
        autoComplete="new-password"
        value={session.keyInput}
        disabled={session.modelSaving}
        onChange={(event) => session.editKey(event.target.value)}
      />
    </SettingsField>
  </div>
</SettingsGroup>
```

这四项原来直接放在 `<form>` 下。替换后，`<form>` 的子节点是这张卡片、原来的 `<div className="flex flex-col gap-3">` 模型区、以及原来的保存区。模型区内部的 `rounded-[8px] border border-split bg-subtle p-3` 和 `@min-[560px]:grid-cols-2` 不要改。

- [ ] **Step 6: Run test to verify it passes**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx`

Expected: PASS。保存请求体仍包含 `fulltextIndex`、`fulltextMaxFileBytes`、`fulltextMaxTotalBytes`。模型块的并排布局测试仍通过。

- [ ] **Step 7: Commit**

```bash
git add web/src/features/settings/SettingsGroup.tsx web/src/features/settings/SettingsField.tsx web/src/features/settings/SettingsDetail.tsx web/src/features/settings/ModelSettings.tsx web/src/features/settings/SettingsSession.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): group related settings into cards

EOF
)"
```

---

### Task 5: 把修改写进内嵌界面

**Files:**
- Modify: `internal/ui/dist/`（`npm run build` 生成，不要手改）
- Test: `internal/server/server_test.go` 里的 `TestEmbeddedHTMLAssetRefsExist`

**Interfaces:**
- Consumes: Task 3 和 Task 4 已提交的界面。
- Produces: `internal/ui/dist` 里可被 `go:embed` 读到的新界面。

- [ ] **Step 1: Rebuild the embedded UI**

Run: `cd web && npm test && npm run build`

Expected: 测试 PASS，构建退出码为 0。产物写到 `internal/ui/dist/`。

- [ ] **Step 2: Run test to verify the embed still loads**

Run: `go test ./internal/server/ -run TestEmbeddedHTMLAssetRefsExist -count=1`

Expected: PASS。

- [ ] **Step 3: Commit**

```bash
git add internal/ui/dist
git commit -m "$(cat <<'EOF'
build(web): embed the search and settings layout

EOF
)"
```
