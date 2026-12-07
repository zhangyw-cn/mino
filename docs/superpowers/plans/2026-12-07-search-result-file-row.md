# 搜索结果文件行 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把全文搜索的文件头收成一行，目录贴在匹配数左侧，最多占行宽的 42%，空间不够时从开头省略。

**Architecture:** 只改 `SearchPane` 的 `FileRow` 标记。路径仍用现有的 `splitSearchPath`。目录的限宽和从开头省略用行内样式完成，测试直接读这些样式。片段行、树线、查询和键盘不动。

**Tech Stack:** React 19、TypeScript、Tailwind 4、Vitest、Testing Library。

**Spec:** `docs/superpowers/specs/2026-12-07-search-result-file-row-design.md`

## Global Constraints

- 文件头是一行，高 22px。树线仍绝对定位在这一行左侧。横排从左到右是文件图标、文件名、目录、匹配数。
- 文件名按内容宽度显示（`flex-grow: 0`，`flex-shrink: 1`，`flex-basis: auto`，`min-width: 4.5em`），空间不够时才从末尾省略。颜色和字号仍是 `text-body text-fg`。
- 目录：有父路径才渲染。目录占用文件名放下之后的剩余空间（`flex-grow: 1`，`flex-shrink: 1`，`flex-basis: 0`），`max-width: 42%`，`min-width: 0`，最多 42%，可以从开头省略到 0。颜色和字号仍是 `text-caption text-muted`。外层 `overflow: hidden`、`white-space: nowrap`、`text-overflow: ellipsis`、`direction: rtl`、`text-align: right`。内层 `direction: ltr`、`unicode-bidi: isolate`。横排 `items-baseline`，文件名行高 `--mino-height-row`，图标和匹配数 `self-center`。警告 `flex-shrink: 1`、`min-width: 0`，窄行里从末尾省略，匹配数保持 `shrink-0`。
- 横排本身 `overflow: hidden`，不换行。左缘 8px，图标 16px，项与项间距 4px（`gap-1`），右侧留 8px。
- `truncated` 为真时，在目录和匹配数之间放「仅索引了一部分」。`flex-shrink: 1`，`min-width: 0`，窄行里从末尾省略。有目录时不加「 · 」。匹配数不收缩。
- 目录、警告、徽章按这个顺序排在文件名右侧。三者里第一个实际渲染的那个使用 `margin-left: auto`。
- 匹配数仍是现有徽章，只写 `matches` 的数字，`flex: none`，样式仍是 `text-caption`、`border-split`、`bg-subtle`、`rounded-icon`、左右内边距 6px。
- 按钮的 `title` 仍是完整路径。点击仍是展开或收起。文件行上按 Enter 仍用 `title` 打开文件。
- 收起后不渲染片段，文件行里也没有片段摘要，树线不出现。
- 不改命中色、树线几何、片段行缩进、搜索框、结果摘要、索引未开启和搜索失败。
- 不改 `splitSearchPath`、`GET /api/fulltext`、快捷键、`--mino-bg-match`。`docs/search.md` 只把收起后的描述改成不显示片段和折叠线，「以文件名为主、所在目录为辅」和 L 形线保持原句。

## File Structure

- `web/src/features/search/SearchPane.tsx` — 只改 `FileRow` 的文件头横排。片段列表、查询、键盘保持原样。
- `web/src/features/search/SearchPane.test.tsx` — 改截断说明的断言，并锁住目录的限宽、从开头省略，以及靠右的是哪一个节点。

不新增文件。不改 `web/src/lib/fulltext.ts`。

---

### Task 1: 文件头一行显示目录

**Files:**
- Modify: `web/src/features/search/SearchPane.tsx`（`FileRow`，约第 48–120 行）
- Test: `web/src/features/search/SearchPane.test.tsx`（约第 259–342 行）

**Interfaces:**
- Consumes: `splitSearchPath(path: string): { name: string; directory: string }`，来自 `web/src/lib/fulltext.ts`。`directory` 为空字符串表示根文件。`SearchFileResult.truncated`、`matches`、`snippets` 不变。
- Produces: 无新导出。文件按钮的 `title` 仍是完整路径，`aria-expanded` 仍表示展开状态。

- [ ] **Step 1: Write the failing test**

在 `web/src/features/search/SearchPane.test.tsx` 里，把「shows the file name, directory, and match badge」整段换成：

```tsx
  it("shows the file name, directory, and match badge on one row", async () => {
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

    const row = file.querySelector(".h-row");
    const name = [...file.querySelectorAll("span")].find((el) => el.textContent === "sample.md");
    const directory = [...file.querySelectorAll("span")].find((el) => el.textContent === "docs");
    const badge = file.querySelector("span.border-split");
    expect(row?.className).toContain("overflow-hidden");
    expect(name?.parentElement).toBe(row);
    expect(name?.className).toContain("truncate");
    expect(name?.style.flexGrow).toBe("0");
    expect(name?.style.flexShrink).toBe("1");
    expect(name?.style.flexBasis).toBe("auto");
    expect(name?.style.minWidth).toBe("4.5em");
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
    expect(badge?.parentElement).toBe(row);
    expect((badge as HTMLElement).style.marginLeft).toBe("");
  });
```

把「omits the directory for a root file and shows truncation on its own line」整段换成：

```tsx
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
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="根" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("README.md");
    const row = file.querySelector(".h-row");
    const warning = [...file.querySelectorAll("span")].find((el) => el.textContent === "仅索引了一部分");
    const badge = file.querySelector("span.border-split");
    expect(file).toHaveTextContent("README.md");
    expect(file).not.toHaveTextContent("docs");
    expect(warning?.parentElement).toBe(row);
    expect(warning?.className).toContain("shrink-0");
    expect(warning?.className).not.toContain("truncate");
    expect(warning?.style.marginLeft).toBe("auto");
    expect(warning?.nextElementSibling).toBe(badge);
    expect((badge as HTMLElement).style.marginLeft).toBe("");
  });
```

把「appends truncation to the directory and draws no lines when a file has no snippets」整段换成：

```tsx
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
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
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
    expect(warning?.className).toContain("shrink-0");
    expect(warning?.className).not.toContain("truncate");
    expect(file.textContent).not.toContain(" · 仅索引了一部分");
    expect(file.querySelector(".mino-tree-lines")).toBeNull();
    expect(view.container.querySelector("[data-search-row] .mino-tree-lines")).toBeNull();
  });
```

在这个 `describe` 末尾、结束 `});` 之前再加上：

```tsx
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
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="根" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const file = await view.findByTitle("README.md");
    const badge = file.querySelector("span.border-split") as HTMLElement;
    expect(file).not.toHaveTextContent("仅索引了一部分");
    expect(badge.style.marginLeft).toBe("auto");
  });
```

已提交的测试从「moves the summary into the file row when collapsed」改名为「draws tree lines on snippets and hides lines and snippets when collapsed」。收起后它期望没有片段，也没有树线。

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`

Expected: FAIL。`shows the file name, directory, and match badge on one row` 里，目录节点的 `style.direction` 不是 `rtl`（现在目录在第二行，并且带 `truncate`）。`places truncation between the directory and the badge` 找不到文字恰好是 `仅索引了一部分` 的节点（现在的文字是 ` · 仅索引了一部分`）。

- [ ] **Step 3: Write the minimal implementation**

把 `web/src/features/search/SearchPane.tsx` 里的 `FileRow` 整段换成下面这个。不要加回收起时的第一条片段。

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
        <span className="flex h-row min-w-0 items-baseline gap-1 overflow-hidden pr-2" style={{ paddingLeft: 8 }}>
          <Icon name={fileIconName(file.path)} size={16} />
          <span
            className="truncate"
            style={{ flexGrow: 0, flexShrink: 1, flexBasis: "auto", minWidth: "4.5em" }}
          >
            {name}
          </span>
          {directory ? (
            <span
              className="text-caption text-muted"
              style={{
                maxWidth: "42%",
                minWidth: 0,
                flexGrow: 1,
                flexShrink: 1,
                flexBasis: 0,
                marginLeft: "auto",
                overflow: "hidden",
                whiteSpace: "nowrap",
                textOverflow: "ellipsis",
                direction: "rtl",
                textAlign: "right",
              }}
            >
              <span style={{ direction: "ltr", unicodeBidi: "isolate" }}>{directory}</span>
            </span>
          ) : null}
          {file.truncated ? (
            <span
              className="min-w-0 truncate text-caption text-muted"
              style={{ marginLeft: directory ? undefined : "auto" }}
            >
              仅索引了一部分
            </span>
          ) : null}
          <span
            className="shrink-0 rounded-icon border border-split bg-subtle px-1.5 text-caption text-muted"
            style={{ marginLeft: directory || file.truncated ? undefined : "auto" }}
          >
            {file.matches}
          </span>
        </span>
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

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`

Expected: PASS。

然后跑规格要求的全套前端测试。

Run: `cd web && npm test`

Expected: 退出码 0。

- [ ] **Step 5: Commit**

只暂存这两个文件。工作区里若还有别的改动，不要加进去。

```bash
git add web/src/features/search/SearchPane.tsx web/src/features/search/SearchPane.test.tsx
git commit -m "$(cat <<'EOF'
fix(web): put the search directory on the file row

Keep the nearest directory visible by ellipsizing long paths from the start, and leave the partial-index note on that same row.

EOF
)"
```
