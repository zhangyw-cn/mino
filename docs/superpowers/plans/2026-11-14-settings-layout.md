# Settings Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把设置页改成左侧说明导航加右栏居中阅读列，并把设置控件加高到 30px，模型 ID 与名称在宽阅读列里并排。

**Architecture:** 网格仍是活动栏、侧栏、主栏。设置展开时侧栏轨道改为 `clamp(168px, 主网格宽度 − 活动栏 − 320px, 220px)`，主栏是设置页。阅读列宽 `min(800px, 右栏 − 48px)` 并居中。`SettingsField` 统一字段外壳。模型块用容器查询在 560px 处切换并排。会话、请求和草稿逻辑不改。

**Tech Stack:** React 19、TypeScript、Vitest、Testing Library、Tailwind 4。

**Spec:** `docs/superpowers/specs/2026-11-14-settings-layout-design.md`（2026-11-14 已通过）。

## Global Constraints

- 阅读列宽度是 `min(800px, 右栏宽度 − 48px)`，在右栏内水平居中。实现不用 70% 百分比。
- 导航宽度是 `clamp(168px, 主网格内容宽度 − 活动栏宽度 − 320px, 220px)`。活动栏宽度仍是 `--mino-height-activity`。
- `--mino-height-control` 仍是 22px。设置页新增 `--mino-height-settings: 30px`，Tailwind `--spacing-settings` 使 `h-settings` 为 30px。
- 资源管理器、状态栏、命令中心继续用 `h-control`。设置页的输入框、分段和文字按钮用 `h-settings`，不用 `h-control`。
- 分类顺序与文案：预览 / 立刻生效，工作区 / 下次启动，模型 / 下次对话。按钮的可访问名称仍只是「预览」「工作区」「模型」。
- 字段顺序：标签、控件、一行说明、该项的 `role="alert"`。说明文案不改。项间距 20px。标签到控件 8px。控件到说明 4px。
- 分类名是阅读列第一行，`text-prose`、semibold。右栏没有第二条通栏标题。收起在右栏右上角，可访问名称和 `title` 仍是 `Collapse settings`。
- 短枚举仍是 `radiogroup` + `mino-segment`。选中段同时有 `mino-selected`。悬停不盖住选中底色。
- 忽略规则 `rows={6}`。空行仍在保存时丢掉。端口仍是 `inputMode="numeric"`，不用 `type="number"`。
- 密钥框仍是 `type="password"`、`autoComplete="new-password"`，打开时为空。`keyLine` 四句不变。只有「已填写」时显示清除密钥。
- 一条模型是一块：`bg-subtle`、`border-split`、圆角 8px、内边距 12px。阅读列容器不窄于 560px 时，模型 ID 与名称各占一半、间距 12px；更窄时上下排列、间距 8px。
- 保存、添加模型、删除、清除密钥宽度随文字，不拉满阅读列。
- 不改 `docs/config.md`、`docs/config-ui.md`、Go、配置接口、模型接口、`model-form.ts`。
- 预览 iframe 在设置展开时仍 `hidden` + `inert`，收起后不重建。Escape、命令中心、状态栏宽度菜单不改。
- `web/src` 组件里不写原始 hex，也不写 `rgb(` / `hsl(`。
- 工作区里有无关的 `internal/ui/dist` 改动。每步提交只 `git add` 该步列出的路径。

## File structure

- `web/src/styles/index.css` — `--mino-height-settings` 与 `--spacing-settings`。
- `web/src/styles/settings-tokens.test.ts` — 断言这两个变量存在，且 `--mino-height-control` 仍是 22px。
- `web/src/features/settings/SettingsField.tsx` — 唯一的字段外壳。
- `web/src/features/settings/SettingsDetail.tsx` — 阅读列、分类名、收起按钮、预览与工作区字段。
- `web/src/features/settings/ModelSettings.tsx` — 模型字段与模型块。
- `web/src/features/settings/SettingsCategoryList.tsx` — 两行导航，可访问名称仍是分类名。
- `web/src/app/WorkbenchApp.tsx` — 设置展开时的网格轨道，收起按钮移出侧栏。
- `web/src/features/settings/SettingsSession.test.tsx` — 阅读列、控件高度、导航说明、模型块。
- `web/src/app/WorkbenchApp.settings.test.tsx` — 收起按钮的位置，以及分类标题改为 heading。

---

### Task 1: 设置控件高度 token

**Files:**
- Modify: `web/src/styles/index.css`
- Create: `web/src/styles/settings-tokens.test.ts`
- Test: `web/src/styles/settings-tokens.test.ts`

**Interfaces:**
- Consumes: 现有的 `--mino-height-control: 22px` 与 `@theme inline` 里的 `--spacing-control`。
- Produces: `--mino-height-settings: 30px`，以及 `@theme inline` 中的 `--spacing-settings: var(--mino-height-settings)`。之后的组件用 `h-settings`。

- [ ] **Step 1: Write the failing test**

创建 `web/src/styles/settings-tokens.test.ts`：

```ts
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./index.css", import.meta.url), "utf8");

describe("settings control token", () => {
  it("keeps the workbench control at 22px and adds a 30px settings control", () => {
    expect(css).toContain("--mino-height-control: 22px;");
    expect(css).toContain("--mino-height-settings: 30px;");
    expect(css).toContain("--spacing-settings: var(--mino-height-settings);");
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/styles/settings-tokens.test.ts`

Expected: FAIL，`index.css` 里没有 `--mino-height-settings`。

- [ ] **Step 3: Add the token**

在 `web/src/styles/index.css` 的 `:root` 里，`--mino-height-control: 22px;` 下一行加：

```css
  --mino-height-settings: 30px;
```

在 `@theme inline` 里，`--spacing-control: var(--mino-height-control);` 下一行加：

```css
  --spacing-settings: var(--mino-height-settings);
```

浅色主题那一段不要再写一遍高度。两个主题共用 `:root` 里的尺寸。

- [ ] **Step 4: Run the test to verify it passes**

Run: `cd web && npx vitest run src/styles/settings-tokens.test.ts`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/styles/index.css web/src/styles/settings-tokens.test.ts
git commit -m "$(cat <<'EOF'
feat(web): add a 30px settings control height

EOF
)"
```

---

### Task 2: 共用字段外壳，设置控件改为 30px

**Files:**
- Create: `web/src/features/settings/SettingsField.tsx`
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/features/settings/ModelSettings.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`

**Interfaces:**
- Consumes: Task 1 的 `h-settings`。
- Produces: `SettingsField({ label, caption, children, error, labelId, after })`。`labelId` 有值时，标签是带这个 id 的 `span`，子节点不包在 `label` 里，供 `radiogroup` 的 `aria-labelledby` 使用。`after` 渲染在说明和错误之后。没有 `labelId` 时，标签是 `label`，子节点在标签内。

- [ ] **Step 1: Write the failing test**

在 `SettingsSession.test.tsx` 的 `describe("SettingsSession")` 末尾添加：

```tsx
  it("uses the 30px settings control and a six-row ignore list", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    const widthGroup = view.getByRole("radiogroup", { name: "预览宽度" });
    expect(widthGroup.className).toContain("h-settings");
    expect(widthGroup.className).not.toContain("h-control");

    await user.click(view.getByRole("button", { name: "工作区" }));
    const port = view.getByRole("textbox", { name: "端口" });
    expect(port.className).toContain("h-settings");
    expect(port.className).not.toContain("h-control");
    expect(port).toHaveAttribute("inputmode", "numeric");
    expect(port).not.toHaveAttribute("type", "number");
    const ignore = view.getByRole("textbox", { name: "忽略规则" });
    expect(ignore.tagName).toBe("TEXTAREA");
    expect(ignore).toHaveAttribute("rows", "6");
    const save = view.getByRole("button", { name: "保存" });
    expect(save.className).toContain("h-settings");
    expect(save.className).toContain("w-fit");
    expect(save.className).not.toContain("h-control");
  });
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx -t "uses the 30px settings control"`

Expected: FAIL，预览宽度分组的 class 仍含 `h-control`，忽略规则的 `rows` 仍是 4。

- [ ] **Step 3: Add SettingsField and switch the existing controls**

创建 `web/src/features/settings/SettingsField.tsx`：

```tsx
import type { ReactNode } from "react";

export type SettingsFieldProps = {
  label: string;
  caption: string;
  children: ReactNode;
  error?: string | null;
  labelId?: string;
  after?: ReactNode;
};

export function SettingsField({
  label,
  caption,
  children,
  error,
  labelId,
  after,
}: SettingsFieldProps) {
  return (
    <div className="flex flex-col">
      {labelId ? (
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

`mt-2` 是 8px，`mt-1` 是 4px，`gap-2` 是 8px。父级表单用 `gap-5`（20px）。

删掉 `SettingsDetail.tsx` 和 `ModelSettings.tsx` 里各自的 `Field` 函数。两处改为 `import { SettingsField } from "./SettingsField";`。

`SettingsDetail.tsx` 的工作区表单改为 `className="flex flex-col gap-5 px-3 py-2 text-fg"`。四个 `Field` 改为 `SettingsField`。输入框 class 从 `h-control rounded-control border border-line bg-canvas px-2` 改为 `h-settings w-full rounded-control border border-line bg-canvas px-2.5`。忽略规则 `rows={6}`，class 为 `w-full rounded-control border border-line bg-canvas px-2.5 py-1`。保存按钮 class 为 `mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5`。

预览宽度改成：

```tsx
<SettingsField
  label="预览宽度"
  labelId="preview-width-label"
  caption="立刻用于所有 Markdown 文件。"
  error={widthError}
>
  <div
    role="radiogroup"
    aria-labelledby="preview-width-label"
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
```

预览页外包一层 `<div className="flex flex-col gap-5 px-3 py-2">`，删掉现在包在分段外的那层 `flex flex-col gap-1` 和单独的说明段落。错误只从 `SettingsField` 的 `error` 出来一次。

`ModelSettings.tsx` 的表单同样改为 `gap-5`。显示名、API 地址的输入框用上面的 `h-settings w-full ... px-2.5`。协议分组的 class 改为 `flex h-settings w-fit overflow-hidden rounded-control border border-line`，并用 `SettingsField` 的 `labelId="llm-protocol-label"`，说明仍是「OpenAI 走 Chat Completions。Anthropic 走 Messages。」。密钥输入框同样换成 `h-settings`。清除密钥、添加模型、删除、保存都加上 `h-settings w-fit`，去掉会把按钮拉高到整行以外的高度类。模型行里的输入框也换成 `h-settings`。这一步先不要改模型行的横排结构，Task 5 再改。

密钥用 `after` 放状态句和清除按钮，说明仍由 `SettingsField` 渲染：

```tsx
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
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx`

Expected: PASS。若工作区测试只因「预览」标题的 `span` 选择器失败，先不要改选择器，那是 Task 3 的事；本步结束时 `SettingsSession.test.tsx` 必须全绿。工作台测试本步也应仍然全绿，因为标题 `span` 还在。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsField.tsx web/src/features/settings/SettingsDetail.tsx web/src/features/settings/ModelSettings.tsx web/src/features/settings/SettingsSession.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): use one settings field shell at 30px

EOF
)"
```

---

### Task 3: 右栏阅读列和分类名

**Files:**
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: Task 2 的 `SettingsField` 和表单。`SettingsDetail` 已有的 `concealed`。
- Produces: 阅读列根节点 class 含 `@container`、`mx-auto` 和 `w-[min(800px,calc(100%-48px))]`。分类名是 `h2`，可访问名称是当前分类。本步还不把收起按钮放进右栏。

- [ ] **Step 1: Write the failing test**

在 `SettingsSession.test.tsx` 添加：

```tsx
  it("centers a reading column whose max width is 800px", () => {
    const view = render(<SessionTree />);
    const title = view.getByRole("heading", { name: "预览" });
    expect(title.className).toContain("text-prose");
    expect(title.className).toContain("font-semibold");
    const column = title.parentElement;
    expect(column?.className).toContain("@container");
    expect(column?.className).toContain("mx-auto");
    expect(column?.className).toContain("w-[min(800px,calc(100%-48px))]");
  });
```

把 `SettingsSession.test.tsx` 里这行：

```tsx
    expect(view.getByText("模型", { selector: "span" })).toBeTruthy();
```

换成：

```tsx
    expect(view.getByRole("heading", { name: "模型" })).toBeTruthy();
```

把 `WorkbenchApp.settings.test.tsx` 里这行：

```tsx
    expect(view.getByText("预览", { selector: "span" })).toBeTruthy();
```

换成：

```tsx
    expect(view.getByRole("heading", { name: "预览" })).toBeTruthy();
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx -t "centers a reading column"`

Expected: FAIL，找不到 heading「预览」。现有标题是 `span`。

- [ ] **Step 3: Replace the detail header with the reading column**

删掉 `SettingsDetail` 里这整块标题条：

```tsx
      <div className="flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg">
        <span>{title}</span>
      </div>
```

滚动区域里，三个分类分支的最外层都放进同一个阅读列。结构是：

```tsx
<div className="min-h-0 flex-1 overflow-y-auto">
  <div className="@container mx-auto flex w-[min(800px,calc(100%-48px))] flex-col gap-5 py-4">
    <h2 className="text-prose font-semibold text-fg">{title}</h2>
    {session.category === "preview" ? (
      /* 预览的 SettingsField，不再包一层 px-3 */
      ...
    ) : session.category === "model" ? (
      /* 错误、重试或 ModelSettings */
      ...
    ) : (
      /* 工作区错误或表单。表单去掉 px-3，保留 gap-5 */
      ...
    )}
  </div>
</div>
```

加载失败时的「重试」按钮 class 改为 `mino-chrome-button mt-2 h-settings w-fit rounded-control border border-line px-2.5`。重试和错误放在阅读列里、标题下面。

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsDetail.tsx web/src/features/settings/SettingsSession.test.tsx web/src/app/WorkbenchApp.settings.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): center the settings reading column

EOF
)"
```

---

### Task 4: 导航的一行说明

**Files:**
- Modify: `web/src/features/settings/SettingsCategoryList.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`

**Interfaces:**
- Consumes: `SettingsCategory` 与 `useSettingsSession()`。
- Produces: 三个按钮的 `aria-label` 分别是「预览」「工作区」「模型」。可见的第二行是「立刻生效」「下次启动」「下次对话」。按钮不再有 `h-row`。

- [ ] **Step 1: Write the failing test**

在 `SettingsSession.test.tsx` 添加：

```tsx
  it("shows when each category applies under its name", () => {
    const view = render(<SessionTree />);
    expect(view.getByRole("button", { name: "预览" })).toHaveAccessibleName("预览");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAccessibleName("工作区");
    expect(view.getByRole("button", { name: "模型" })).toHaveAccessibleName("模型");
    expect(view.getByText("立刻生效")).toBeTruthy();
    expect(view.getByText("下次启动")).toBeTruthy();
    expect(view.getByText("下次对话")).toBeTruthy();
    expect(view.getByRole("button", { name: "预览" }).className).not.toContain("h-row");
  });
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx -t "shows when each category applies"`

Expected: FAIL，页面上没有「立刻生效」。

- [ ] **Step 3: Render the caption under the category name**

把 `SettingsCategoryList.tsx` 换成：

```tsx
import { useSettingsSession, type SettingsCategory } from "./SettingsSession";

const CATEGORIES: { id: SettingsCategory; label: string; caption: string }[] = [
  { id: "preview", label: "预览", caption: "立刻生效" },
  { id: "workspace", label: "工作区", caption: "下次启动" },
  { id: "model", label: "模型", caption: "下次对话" },
];

export function SettingsCategoryList() {
  const { category, setCategory } = useSettingsSession();
  return (
    <div className="flex flex-col">
      {CATEGORIES.map((item) => {
        const selected = category === item.id;
        return (
          <button
            key={item.id}
            type="button"
            aria-label={item.label}
            className={`mino-list-row flex w-full flex-col items-start px-2 py-1.5 text-left ${
              selected ? "mino-selected" : ""
            }`}
            aria-current={selected ? "true" : undefined}
            onClick={() => setCategory(item.id)}
          >
            <span className="text-body text-fg">{item.label}</span>
            <span className="text-caption text-muted">{item.caption}</span>
          </button>
        );
      })}
    </div>
  );
}
```

`aria-label` 让可访问名称停在分类名上，说明文字仍能被 `getByText` 找到。保留 `mino-list-row`，这样悬停和选中底色仍走现有样式。不要加 `h-row`。

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx`

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsCategoryList.tsx web/src/features/settings/SettingsSession.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): show when each settings category applies

EOF
)"
```

---

### Task 5: 模型块

**Files:**
- Modify: `web/src/features/settings/ModelSettings.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`

**Interfaces:**
- Consumes: `session.modelRows`、`editModelId`、`editModelName`、`selectDefaultModel`、`deleteModel`、`addModel`。输入的可访问名称仍是「模型 ID」和「名称」。默认项仍是 `name="llm-default-model"` 的 radio，可访问名称是「默认」。
- Produces: 每条模型的根节点 class 含 `rounded-[8px] border border-split bg-subtle p-3`。ID 与名称的网格 class 含 `grid-cols-1 gap-2 @min-[560px]:grid-cols-2 @min-[560px]:gap-3`。

- [ ] **Step 1: Write the failing test**

在 `SettingsSession.test.tsx` 添加。测试数据用一条已保存的模型：

```tsx
  it("lays a model id beside its name inside one block", async () => {
    const user = userEvent.setup();
    const view = render(
      <SessionTree
        llm={{
          ...emptyLLM,
          displayName: "助手",
          baseUrl: "https://api.example.com/v1",
          keyConfigured: false,
          defaultModel: "claude-sonnet-4-5",
          models: [{ id: "claude-sonnet-4-5", name: "Sonnet" }],
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "模型" }));
    const id = view.getByRole("textbox", { name: "模型 ID" });
    const name = view.getByRole("textbox", { name: "名称" });
    const pair = id.parentElement?.parentElement;
    expect(pair?.className).toContain("grid-cols-1");
    expect(pair?.className).toContain("gap-2");
    expect(pair?.className).toContain("@min-[560px]:grid-cols-2");
    expect(pair?.className).toContain("@min-[560px]:gap-3");
    expect(pair?.contains(name)).toBe(true);
    const block = pair?.parentElement;
    expect(block?.className).toContain("bg-subtle");
    expect(block?.className).toContain("border-split");
    expect(block?.className).toContain("rounded-[8px]");
    expect(block?.className).toContain("p-3");
    expect(block?.contains(view.getByRole("radio", { name: "默认" }))).toBe(true);
    expect(block?.contains(view.getByRole("button", { name: "删除" }))).toBe(true);
  });
```

jsdom 不计算容器查询。测试只检查 class，不检查用上的列数。

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx -t "lays a model id beside its name"`

Expected: FAIL。现在 ID 和名称在 `flex flex-wrap` 的一行里，没有 `rounded-[8px]`。

- [ ] **Step 3: Replace the model row with a block**

在 `ModelSettings.tsx` 里，把 `session.modelRows.map` 那一整段换成：

```tsx
      <div className="flex flex-col gap-3">
        <div className="text-body text-fg">模型</div>
        {session.modelRows.map((row, index) => (
          <div key={row.key} className="rounded-[8px] border border-split bg-subtle p-3">
            <div className="grid grid-cols-1 gap-2 @min-[560px]:grid-cols-2 @min-[560px]:gap-3">
              <label className="flex flex-col gap-2 text-body text-fg">
                模型 ID
                <input
                  className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                  value={row.id}
                  disabled={session.modelSaving}
                  onChange={(event) => session.editModelId(index, event.target.value)}
                />
              </label>
              <label className="flex flex-col gap-2 text-body text-fg">
                名称
                <input
                  className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                  value={row.name}
                  disabled={session.modelSaving}
                  onChange={(event) => session.editModelName(index, event.target.value)}
                />
              </label>
            </div>
            <div className="mt-2 flex gap-2">
              <label
                className={`mino-segment flex h-settings w-fit items-center rounded-control border border-line px-2.5 ${
                  index === session.defaultModelIndex ? "mino-selected" : ""
                }`}
              >
                <input
                  className="sr-only"
                  type="radio"
                  name="llm-default-model"
                  checked={index === session.defaultModelIndex}
                  disabled={session.modelSaving}
                  onChange={() => session.selectDefaultModel(index)}
                />
                默认
              </label>
              <button
                type="button"
                className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
                disabled={session.modelSaving}
                onClick={() => session.deleteModel(index)}
              >
                删除
              </button>
            </div>
          </div>
        ))}
        <button
          type="button"
          className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
          disabled={session.modelSaving}
          onClick={session.addModel}
        >
          添加模型
        </button>
        <p className="text-caption text-muted">
          每条包含模型 ID 和显示名。对话使用标为默认的那一条。
        </p>
      </div>
```

阅读列在 Task 3 已经是 `@container`。`@min-[560px]:` 相对的是最近的容器，也就是阅读列。不要再在模型块上设第二个容器。

`gap-3` 在块与块之间是 12px。`p-3` 是 12px。`mt-2` 和底部的 `gap-2` 是 8px。

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npx vitest run src/features/settings/SettingsSession.test.tsx`

Expected: PASS。已有的「删除后默认项落到第一条」「只填了 ID 不能保存」仍通过，因为标签文字和 radio 名称没变。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/ModelSettings.tsx web/src/features/settings/SettingsSession.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): place each model in its own settings block

EOF
)"
```

---

### Task 6: 设置导航轨道，收起按钮移到右栏

**Files:**
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx`
- Test: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: `collapseSidebar`、`settingsButtonRef`、侧栏 id `sidebar`。
- Produces: `SettingsDetail` 新增必填的 `onCollapse: () => void`。设置页根节点 `id="settings-page"`。设置展开且未折叠时，`main` 的 class 含 `grid-cols-[var(--mino-height-activity)_clamp(168px,calc(100%-var(--mino-height-activity)-320px),220px)_minmax(0,1fr)]`。收起按钮不在侧栏内。

- [ ] **Step 1: Write the failing test**

在 `WorkbenchApp.settings.test.tsx` 的 `"opens settings from the activity bar and drops the draft on Explorer"` 里，把：

```tsx
    expect(within(aside).getByRole("button", { name: "Collapse settings" })).toBeTruthy();
```

换成：

```tsx
    expect(within(aside).queryByRole("button", { name: "Collapse settings" })).toBeNull();
    const collapseSettings = view.getByRole("button", { name: "Collapse settings" });
    expect(aside.contains(collapseSettings)).toBe(false);
    expect(view.getByRole("region", { name: "设置页" }).contains(collapseSettings)).toBe(true);
```

在同一个 `describe` 末尾添加：

```tsx
  it("gives the settings nav a clamped track", async () => {
    const user = userEvent.setup();
    stubApis();
    const view = render(<WorkbenchApp />);
    const main = view.container.querySelector("main");
    expect(main?.className).toContain(
      "grid-cols-[var(--mino-height-activity)_min(var(--mino-sidebar-width),32vw)_1fr]",
    );
    await user.click(view.getByRole("button", { name: "设置" }));
    expect(main?.className).toContain(
      "grid-cols-[var(--mino-height-activity)_clamp(168px,calc(100%-var(--mino-height-activity)-320px),220px)_minmax(0,1fr)]",
    );
    await user.click(view.getByRole("button", { name: "Collapse settings" }));
    expect(main?.className).toContain("grid-cols-[var(--mino-height-activity)_0px_1fr]");
  });
```

已有的 `"keeps the draft and the preview iframe while the sidebar is collapsed"` 仍点击名为 `Collapse settings` 的按钮，并期望焦点回到活动栏的「设置」。不要改那个断言。

- [ ] **Step 2: Run the test to verify it fails**

Run: `cd web && npx vitest run src/app/WorkbenchApp.settings.test.tsx -t "opens settings from the activity bar|gives the settings nav"`

Expected: FAIL。收起按钮仍在侧栏里，网格 class 仍是侧栏的 `min(var(--mino-sidebar-width),32vw)`。

- [ ] **Step 3: Move the collapse button and switch the grid track**

`SettingsDetailProps` 增加 `onCollapse: () => void`。根节点改为：

```tsx
<div
  id="settings-page"
  role="region"
  aria-label="设置页"
  className="relative flex min-h-0 flex-1 flex-col bg-canvas"
  hidden={concealed}
  inert={concealed}
>
  <div className="flex h-header shrink-0 items-center justify-end px-2">
    <button
      type="button"
      className="mino-icon-button grid size-6 place-items-center rounded-icon text-fg"
      aria-label="Collapse settings"
      title="Collapse settings"
      onClick={onCollapse}
    >
      <Icon name="collapse" size={16} />
    </button>
  </div>
  {/* Task 3 的滚动区和阅读列留在这个按钮行下面 */}
</div>
```

`SettingsDetail.tsx` 从 `../components/Icon` 引入 `Icon`，与 `WorkbenchApp` 的引入方式相同。

`SessionTree` 给 `SettingsDetail` 传 `onCollapse={() => {}}`。

`WorkbenchApp.tsx` 把 `gridCols` 换成：

```tsx
  const gridCols = sidebarCollapsed
    ? "grid-cols-[var(--mino-height-activity)_0px_1fr]"
    : sidebarView === "settings"
      ? "grid-cols-[var(--mino-height-activity)_clamp(168px,calc(100%-var(--mino-height-activity)-320px),220px)_minmax(0,1fr)]"
      : "grid-cols-[var(--mino-height-activity)_min(var(--mino-sidebar-width),32vw)_1fr]";
```

侧栏标题行改成：设置视图只有「设置」两个字；资源管理器仍渲染原来的 Expand all、Collapse all、分隔线和 Collapse explorer，包括它们现在的 `onClick`。不要把设置用的 `Collapse settings` 留在侧栏。结构是：

```tsx
<div className="flex h-header shrink-0 items-center justify-between px-2 text-caption font-semibold uppercase tracking-[0.04em] text-muted">
  <span>{sidebarView === "settings" ? "设置" : "Explorer"}</span>
  {sidebarView === "explorer" ? (
    <div className="flex items-center">{/* 现有的资源管理器按钮原样放在这里 */}</div>
  ) : null}
</div>
```

`SettingsDetail` 的调用加上：

```tsx
onCollapse={() => {
  const page = document.getElementById("settings-page");
  const sidebar = document.getElementById("sidebar");
  const focusInside =
    (page?.contains(document.activeElement) ?? false) ||
    (sidebar?.contains(document.activeElement) ?? false);
  collapseSidebar();
  if (!focusInside) return;
  settingsButtonRef.current?.focus();
}}
```

点右栏的收起时，焦点在 `#settings-page` 里，所以会转到活动栏的「设置」。点活动栏按钮折叠时，焦点已经在那个按钮上，不进这个回调。

- [ ] **Step 4: Run the tests to verify they pass**

Run: `cd web && npx vitest run src/app/WorkbenchApp.settings.test.tsx src/features/settings/SettingsSession.test.tsx src/styles/settings-tokens.test.ts`

Expected: PASS。折叠后草稿还在、预览 iframe 是同一个节点、Escape 不离开设置、资源管理器丢掉草稿，这些原断言都还在。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsDetail.tsx web/src/features/settings/SettingsSession.test.tsx web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.settings.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): pin settings collapse to the reading pane

EOF
)"
```

---

### Task 7: 整份前端测试

**Files:**
- Test: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/app/WorkbenchApp.settings.test.tsx`
- Test: `web/src/styles/settings-tokens.test.ts`

**Interfaces:**
- Consumes: Task 1 到 Task 6 的全部界面。
- Produces: 没有新的导出。这一步确认没有漏掉的断言。

- [ ] **Step 1: Run the web test suite**

Run: `cd web && npm test`

Expected: PASS。Go 测试不跑。不要改 `docs/config.md` 或 `docs/config-ui.md`。

- [ ] **Step 2: Stop if a failure is outside settings layout**

若失败来自本计划没列的文件，停下来看失败内容，不要为了变绿去改配置键、请求体或 Go。设置测试失败则回到对应任务修。

没有新的提交，除非 Step 1 暴露了必须改的测试查询。那种修改单独提交：

```bash
git add web/src/features/settings web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.settings.test.tsx web/src/styles/index.css web/src/styles/settings-tokens.test.ts
git commit -m "$(cat <<'EOF'
test(web): align settings layout assertions

EOF
)"
```

只在确实有文件改动时提交。没有改动就不要空提交。
