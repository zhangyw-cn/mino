# Config Item UI Implementation Plan

> **Completed record. Do not execute this plan again.** The work landed on `master` through `88c9e0e`. A later fix replaced `bg-selected` with `mino-segment` and `mino-selected`, so hover does not cover the selected fill. The checked boxes record that execution. They are not a request to run the steps again.

**Goal:** Give the five existing settings a shared label-control-caption shell, lay preview width out as one row of radios, and add the two Chinese config docs.

**Architecture:** `SettingsDetail` keeps the category switch, the workspace draft, and the save path. A local `Field` helper renders the shell for name, port, host, and ignore. Preview width is a `radiogroup` of three radios in one row. Switch, select, and path exist only in `docs/config-ui.md`. No new component file and no Go change.

**Tech Stack:** React 19, TypeScript, Vitest, Testing Library, Tailwind 4.

**Spec:** `docs/superpowers/specs/2026-11-12-config-item-ui-design.md` (approved 2026-11-12).

## Global Constraints

- Field order is title, control, one caption, then that field's `role="alert"` when it has an error.
- Captions: 名称 `命令中心里显示的工作区名。`; 端口 `0 到 65535。0 表示启动时自选。`; 监听地址 `非本机地址会把工作台暴露到网络上。`; 忽略规则 `每行一条 glob。空行会丢掉。`; 预览宽度 `立刻用于所有 Markdown 文件。`
- The host caption is the only host warning. Do not render that sentence twice.
- Restart, save success, save failure, and the local port error stay in the bottom status. Do not copy them into captions.
- Idle, including while a save is in flight: `重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。`
- Saved: `已保存。重启 mino 后生效。`
- Port error: `端口须为 0 到 65535 的整数`
- Width error: `预览宽度未能写入配置`
- Text inputs keep `h-control rounded-control border border-line bg-canvas px-2`. Integer uses `inputMode="numeric"` and does not use `type="number"`.
- Preview width is a `radiogroup` with class `flex` and not `flex-col`. Its radios are named `标宽`, `较宽`, and `全宽`. The native radio circle is visually hidden. Each segment is `mino-segment`. The selected segment also has `mino-selected`, and `.mino-segment.mino-selected:hover` keeps `--mino-bg-selected`. Hover on an unselected segment uses `--mino-bg-hover`. Choosing one still calls `onPreviewWidthChange`.
- Ignore stays a `textarea` with `rows={4}`. Empty lines are still dropped on save.
- Do not build switch, select, or path components. Do not add a config key. Do not edit the Go config, the config API, or the config client.
- Do not change categories, collapse, the draft, Escape, the status-bar width menu, or the command-center title source.
- No raw hex or `rgb(` / `hsl(` in `web/src` components.
- `docs/config.md` and `docs/config-ui.md` are Chinese. `docs/config-ui.md` does not name component files or class names. Its last paragraph is exactly `新增或修改配置项时，在同一次改动中更新 `docs/config.md`。只有新出现一种控件类型时，才修改本文。`
- No test compares the docs to the Go struct.
- The worktree may contain unrelated untracked files. Each commit adds only the paths listed in that step.

## File structure

- `web/src/features/settings/SettingsDetail.tsx` — field shell, five captions, and the single-row preview-width group. Owns the local `Field` helper.
- `web/src/features/settings/SettingsSession.test.tsx` — caption and radiogroup assertions. Existing behavior tests stay.
- `web/src/app/WorkbenchApp.settings.test.tsx` — no edit. Radio names stay `标宽` / `较宽` / `全宽`.
- `docs/config.md` — one section per key.
- `docs/config-ui.md` — seven control types and the sync paragraph.
- `README.md` — one English sentence at the end of the Settings bullet.

---

### Task 1: Field shell and single-row preview width

**Files:**
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/features/settings/SettingsSession.test.tsx`
- Test: `web/src/app/WorkbenchApp.settings.test.tsx` (run only)

**Interfaces:**
- Consumes: `SettingsDetailProps` and `useSettingsSession()` as they exist. `WIDTH_LABELS` and `PreviewWidth` from `web/src/lib/preview-width.ts`.
- Produces: no new exports. `Field` stays private to `SettingsDetail.tsx`. The preview group is `role="radiogroup"` named `预览宽度`.

- [x] **Step 1: Write the failing test**

In `web/src/features/settings/SettingsSession.test.tsx`, add this test inside `describe("SettingsSession")`, after the `"hides the detail stack when concealed"` test:

```tsx
  it("shows one caption under each current field and lays width out in a row", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    const group = view.getByRole("radiogroup", { name: "预览宽度" });
    expect(group.classList.contains("flex")).toBe(true);
    expect(group.classList.contains("flex-col")).toBe(false);
    for (const name of ["标宽", "较宽", "全宽"]) {
      expect(within(group).getByRole("radio", { name })).toBeTruthy();
    }
    expect(view.getByText("立刻用于所有 Markdown 文件。")).toBeTruthy();

    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("命令中心里显示的工作区名。")).toBeTruthy();
    expect(view.getByText("0 到 65535。0 表示启动时自选。")).toBeTruthy();
    expect(view.getAllByText("非本机地址会把工作台暴露到网络上。")).toHaveLength(1);
    expect(view.getByText("每行一条 glob。空行会丢掉。")).toBeTruthy();
  });
```

- [x] **Step 2: Run the test to verify it fails**

Run from `web/`:

```bash
npm test -- src/features/settings/SettingsSession.test.tsx
```

Expected: FAIL. The new test cannot find a `radiogroup` named `预览宽度`.

- [x] **Step 3: Write the minimal implementation**

Replace `web/src/features/settings/SettingsDetail.tsx` with:

```tsx
import type { ReactNode } from "react";
import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";
import { useSettingsSession } from "./SettingsSession";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];

export type SettingsDetailProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  concealed: boolean;
};

function Field({
  label,
  caption,
  children,
}: {
  label: string;
  caption: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      <label className="flex flex-col gap-1">
        {label}
        {children}
      </label>
      <p className="text-caption text-muted">{caption}</p>
    </div>
  );
}

export function SettingsDetail({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  concealed,
}: SettingsDetailProps) {
  const session = useSettingsSession();
  const title = session.category === "preview" ? "预览" : "工作区";

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-canvas" hidden={concealed} inert={concealed}>
      <div className="flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg">
        <span>{title}</span>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {session.category === "preview" ? (
          <div className="flex flex-col gap-1 px-3 py-2 text-ui text-fg">
            <span id="preview-width-label">预览宽度</span>
            <div
              role="radiogroup"
              aria-labelledby="preview-width-label"
              className="flex h-control w-fit overflow-hidden rounded-control border border-line"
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
            <p className="text-caption text-muted">立刻用于所有 Markdown 文件。</p>
            {widthError ? <p role="alert">{widthError}</p> : null}
          </div>
        ) : !session.workspace ? (
          session.loadError ? (
            <div className="px-3 py-2 text-ui text-fg">
              <p role="alert">{session.loadError}</p>
              <button
                type="button"
                className="mino-chrome-button mt-2 h-control rounded-control border border-line px-2"
                onClick={session.onRetry}
              >
                重试
              </button>
            </div>
          ) : null
        ) : (
          <form
            className="flex flex-col gap-3 px-3 py-2 text-ui text-fg"
            onSubmit={(event) => {
              event.preventDefault();
              void session.save();
            }}
          >
            <Field label="名称" caption="命令中心里显示的工作区名。">
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.name}
                disabled={session.saving}
                onChange={(event) => session.editName(event.target.value)}
              />
            </Field>
            <Field label="端口" caption="0 到 65535。0 表示启动时自选。">
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.port}
                inputMode="numeric"
                disabled={session.saving}
                onChange={(event) => session.editPort(event.target.value)}
              />
            </Field>
            <Field label="监听地址" caption="非本机地址会把工作台暴露到网络上。">
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.host}
                disabled={session.saving}
                onChange={(event) => session.editHost(event.target.value)}
              />
            </Field>
            <Field label="忽略规则" caption="每行一条 glob。空行会丢掉。">
              <textarea
                rows={4}
                className="rounded-control border border-line bg-canvas px-2 py-1"
                value={session.ignoreText}
                disabled={session.saving}
                onChange={(event) => session.editIgnore(event.target.value)}
              />
            </Field>
            <div className="flex flex-col gap-1">
              <button
                type="submit"
                className="mino-chrome-button h-control rounded-control border border-line px-2"
                disabled={session.saving}
              >
                保存
              </button>
              <p role="status" className="text-caption text-muted">
                {session.status}
              </p>
            </div>
          </form>
        )}
      </div>
    </div>
  );
}
```

- [x] **Step 4: Run the tests to verify they pass**

Run from `web/`:

```bash
npm test -- src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx
```

Expected: PASS, including the existing radio, save, port-error, width-error, and draft tests. Do not edit `WorkbenchApp.settings.test.tsx`.

Run from the repo root:

```bash
go test ./...
```

Expected: PASS. Do not edit Go files.

- [x] **Step 5: Commit**

```bash
git add web/src/features/settings/SettingsDetail.tsx web/src/features/settings/SettingsSession.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): caption each setting and put preview width on one row

EOF
)"
```

---

### Task 2: Config key catalog and control standard

**Files:**
- Create: `docs/config.md`
- Create: `docs/config-ui.md`
- Modify: `README.md`

**Interfaces:**
- Consumes: the captions and control rules from Task 1 and the spec. No code imports these files.
- Produces: `docs/config.md` and `docs/config-ui.md`. The README Settings bullet ends with the new sentence.

- [x] **Step 1: Write the key catalog**

Create `docs/config.md`:

```markdown
# 配置项

工作区配置在 `<dir>/.mino/config.toml`。设置里的「预览」和「工作区」编辑下面这些键。

## name

- 键名：`name`
- 类型：文本
- 默认值：工作区目录名
- 何时生效：下次启动
- 设置位置：工作区 / 名称
- 说明：命令中心里显示的工作区名。

## port

- 键名：`port`
- 类型：整数
- 默认值：`0`
- 何时生效：下次启动。当前进程若带 `--port`，正在听的端口以命令行为准
- 设置位置：工作区 / 端口
- 说明：0 到 65535。0 表示启动时自选。

`0` 表示启动时自选端口。

## host

- 键名：`host`
- 类型：文本
- 默认值：`127.0.0.1`
- 何时生效：下次启动
- 设置位置：工作区 / 监听地址
- 说明：非本机地址会把工作台暴露到网络上。

## ignore

- 键名：`ignore`
- 类型：字符串列表
- 默认值：空
- 何时生效：下次启动
- 设置位置：工作区 / 忽略规则
- 说明：每行一条 glob。空行会丢掉。

空表示没有额外规则。`.mino`、`.git`、`.hg`、`.svn` 和 `node_modules` 及其嵌套副本始终由程序忽略，不写入这一项。

## preview_width

- 键名：`preview_width`
- 类型：短枚举，`standard` / `wide` / `full`
- 默认值：`wide`
- 何时生效：立刻，作用于所有 Markdown 文件
- 设置位置：预览 / 预览宽度
- 说明：立刻用于所有 Markdown 文件。

`standard` 是标宽，`wide` 是较宽，`full` 是全宽。缺失或无法识别时读成 `wide`。
```

- [x] **Step 2: Write the control standard**

Create `docs/config-ui.md`:

```markdown
# 配置项界面

每一项按这个顺序排列：标题、控件、一行说明。说明只解释这个值是什么。重启何时生效、保存成功、保存失败，以及端口这类整项校验失败，用类别底部的状态句，不写进说明。某一项自己的错误出现在说明下面。

## 文本

单行输入。现在用于名称和监听地址。

## 整数

单行输入，使用数字键盘，没有微调按钮。现在用于端口。

## 短枚举

2 到 4 个短选项，并且这几个词放得进一行时，排成一行分段。选中段使用选中底色，悬停不会盖住它。语义是单选。键盘焦点落在当前段上。现在用于预览宽度：标宽、较宽、全宽。点一项立刻生效。

几个词放不进一行，或选项多于 4 个时，不用竖排单选，改用下拉。放不进一行由写配置的人判断，界面不做运行时测量。

## 字符串列表

多行文本，一行一条。现在用于忽略规则。空行在保存时丢掉。

## 开关

标题和开关在同一行，说明在该行下面。现在没有这种配置项，不做出控件。

## 下拉

铺满一行的下拉列表。现在没有这种配置项，不做出控件。选项多于 4 个，或短枚举的词放不进一行时使用。

## 路径

单行文本，没有浏览按钮。现在没有这种配置项，不做出控件。

新增或修改配置项时，在同一次改动中更新 `docs/config.md`。只有新出现一种控件类型时，才修改本文。
```

- [x] **Step 3: Point the README at the catalog**

In `README.md`, replace the end of the Settings bullet. The old ending is:

```markdown
The port field shows the file value; `--port` still wins for the current process.
```

The new ending is:

```markdown
The port field shows the file value; `--port` still wins for the current process. The keys, defaults, and when each value applies are listed in `docs/config.md`.
```

Do not edit the status-bar paragraph.

- [x] **Step 4: Check the docs**

Run from the repo root:

```bash
rg -n "命令中心里显示的工作区名。|0 到 65535。0 表示启动时自选。|非本机地址会把工作台暴露到网络上。|每行一条 glob。空行会丢掉。|立刻用于所有 Markdown 文件。" docs/config.md
rg -n "文本|整数|短枚举|字符串列表|开关|下拉|路径" docs/config-ui.md
rg -n "新增或修改配置项时，在同一次改动中更新 \`docs/config.md\`。只有新出现一种控件类型时，才修改本文。" docs/config-ui.md
rg -n "The keys, defaults, and when each value applies are listed in \`docs/config.md\`." README.md
rg -n "SettingsDetail|h-control|rounded-control|bg-selected" docs/config-ui.md docs/config.md
```

Expected: the first four commands print matches. The caption command prints all five sentences. The last command prints no matches.

- [x] **Step 5: Commit**

```bash
git add docs/config.md docs/config-ui.md README.md
git commit -m "$(cat <<'EOF'
docs: describe config keys and their setting controls

EOF
)"
```
