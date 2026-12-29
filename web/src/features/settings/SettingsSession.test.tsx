import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { IconCatalog, IconState, WorkspaceConfig } from "../../lib/api";
import { ICON_TEXT_ERROR } from "../icons/icon-draft";
import type { IconSettingsData } from "../icons/useWorkspaceIcon";
import { SettingsCategoryList } from "./SettingsCategoryList";
import { SettingsDetail } from "./SettingsDetail";
import { SettingsSession, type WorkspaceSave } from "./SettingsSession";

const workspace: WorkspaceConfig = {
  name: "demo",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "wide",
  fulltextIndex: false,
  fulltextMaxFileBytes: 4194304,
  fulltextMaxTotalBytes: 209715200,
  icon: { mode: "auto" },
};

const emptyLLM = {
  displayName: "",
  baseUrl: "",
  protocol: "openai-completions",
  keyConfigured: false,
  defaultModel: "",
  models: [] as { id: string; name: string }[],
};

const iconCurrent: IconState = {
  version: "v1",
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

const iconCatalog: IconCatalog = {
  colors: [
    { id: "indigo", label: "靛蓝", value: "#3730A3" },
    { id: "slate", label: "石板", value: "#334155" },
  ],
  glyphs: [
    { id: "terminal-window", label: "终端", path: "M0 0" },
    { id: "code", label: "代码", path: "M0 0" },
  ],
};

const iconData: IconSettingsData = {
  current: iconCurrent,
  catalog: iconCatalog,
  error: null,
  onRetry: () => {},
};

const modelIdle = "保存后，下次对话即生效。";
const modelSaved = "已保存。下次对话即生效。";

afterEach(() => {
  cleanup();
});

function SessionTree({
  active = true,
  workspace: snapshot = workspace,
  loadError = null,
  widthError = null,
  concealed = false,
  onPreviewWidthChange = () => {},
  onRetry = () => {},
  onSave = () => Promise.resolve(),
  llm = emptyLLM,
  llmError = null,
  onLLMRetry = () => {},
  onSaveModel = () => Promise.resolve(),
  iconData: iconDataSource = iconData,
}: {
  active?: boolean;
  workspace?: WorkspaceConfig | null;
  loadError?: string | null;
  widthError?: string | null;
  concealed?: boolean;
  onPreviewWidthChange?: (width: "standard" | "wide" | "full") => void;
  onRetry?: () => void;
  onSave?: (body: WorkspaceSave) => Promise<void>;
  llm?: typeof emptyLLM | null;
  llmError?: string | null;
  onLLMRetry?: () => void;
  onSaveModel?: (body: {
    displayName: string;
    baseUrl: string;
    protocol: string;
    defaultModel: string;
    models: { id: string; name: string }[];
    apiKey?: string | null;
  }) => Promise<void>;
  iconData?: IconSettingsData;
}) {
  return (
    <SettingsSession
      active={active}
      workspace={snapshot}
      loadError={loadError}
      onRetry={onRetry}
      onSave={onSave}
      llm={llm}
      llmError={llmError}
      onLLMRetry={onLLMRetry}
      onSaveModel={onSaveModel}
      iconData={iconDataSource}
    >
      <SettingsCategoryList />
      <SettingsDetail
        previewWidth="wide"
        onPreviewWidthChange={onPreviewWidthChange}
        widthError={widthError}
        concealed={concealed}
        onCollapse={() => {}}
      />
    </SettingsSession>
  );
}

describe("SettingsSession", () => {
  it("shows preview width first and keeps a workspace draft across categories", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    const preview = view.getByRole("button", { name: "预览" });
    const workspaceButton = view.getByRole("button", { name: "工作区" });
    expect(preview.compareDocumentPosition(workspaceButton) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(preview).toHaveAttribute("aria-current", "true");
    expect(preview.className).toContain("mino-selected");
    expect(workspaceButton).not.toHaveAttribute("aria-current");
    expect(workspaceButton).not.toHaveAttribute("aria-pressed");
    expect(view.getByRole("radio", { name: "较宽" })).toBeChecked();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();

    await user.click(workspaceButton);
    const name = view.getByRole("textbox", { name: "名称" });
    expect(name).toHaveValue("demo");
    expect(view.queryByRole("radio", { name: "较宽" })).toBeNull();
    await user.type(name, "x");
    await user.click(preview);
    await user.click(preview);
    await user.click(workspaceButton);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demox");
  });

  it("shows when each category applies under its name", () => {
    const view = render(<SessionTree />);
    expect(view.getByRole("button", { name: "预览" })).toHaveAccessibleName("预览");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAccessibleName("工作区");
    expect(view.getByRole("button", { name: "模型" })).toHaveAccessibleName("模型");
    expect(view.getByRole("button", { name: "预览" })).toHaveAccessibleDescription("立刻生效");
    expect(view.getByRole("button", { name: "工作区" })).toHaveAccessibleDescription("保存后生效");
    expect(view.getByRole("button", { name: "模型" })).toHaveAccessibleDescription("下次对话");
    expect(view.getByText("立刻生效")).toBeTruthy();
    expect(view.getByText("保存后生效")).toBeTruthy();
    expect(view.getByText("下次对话")).toBeTruthy();
    expect(view.getByRole("button", { name: "预览" }).className).not.toContain("h-row");
  });

  it("shows a retry and no text fields when config has not loaded", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    const view = render(
      <SessionTree workspace={null} loadError="无法读取配置" onRetry={onRetry} />,
    );
    expect(view.getByRole("radio", { name: "较宽" })).toBeTruthy();
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("alert")).toHaveTextContent("无法读取配置");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("updates width immediately and saves only workspace fields", async () => {
    const user = userEvent.setup();
    const onPreviewWidthChange = vi.fn();
    const onSave = vi.fn().mockResolvedValue(undefined);
    const view = render(
      <SessionTree onPreviewWidthChange={onPreviewWidthChange} onSave={onSave} />,
    );
    await user.click(view.getByRole("radio", { name: "全宽" }));
    expect(onPreviewWidthChange).toHaveBeenCalledWith("full");

    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.clear(view.getByRole("textbox", { name: "名称" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "renamed");
    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "08");
    await user.clear(view.getByRole("textbox", { name: "忽略规则" }));
    await user.type(view.getByRole("textbox", { name: "忽略规则" }), "a/**{Enter}{Enter}  b/**  ");
    await user.click(view.getByRole("button", { name: "保存" }));

    expect(onSave).toHaveBeenCalledWith({
      name: "renamed",
      port: 8,
      host: "127.0.0.1",
      ignore: ["a/**", "b/**"],
      fulltextIndex: false,
      fulltextMaxFileBytes: 4194304,
      fulltextMaxTotalBytes: 209715200,
    });
    expect(view.getByRole("status")).toHaveTextContent(
      "已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。",
    );
  });

  it("keeps an invalid port local and restores the idle sentence after an edit", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn().mockRejectedValue(new Error("监听地址不能为空"));
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));

    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "1.5");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSave).not.toHaveBeenCalled();
    expect(view.getByRole("status")).toHaveTextContent("端口须为 0 到 65535 的整数");
    expect(view.getByRole("textbox", { name: "端口" })).toHaveValue("1.5");

    await user.clear(view.getByRole("textbox", { name: "端口" }));
    await user.type(view.getByRole("textbox", { name: "端口" }), "9");
    await user.clear(view.getByRole("textbox", { name: "监听地址" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSave).toHaveBeenCalledWith({
      name: "demo",
      port: 9,
      host: "",
      ignore: ["tmp/**"],
      fulltextIndex: false,
      fulltextMaxFileBytes: 4194304,
      fulltextMaxTotalBytes: 209715200,
    });
    expect(view.getByRole("status")).toHaveTextContent("监听地址不能为空");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");

    await user.type(view.getByRole("textbox", { name: "名称" }), "x");
    expect(view.getByRole("status")).toHaveTextContent(
      "保存后图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
    );
  });

  it("disables workspace fields while a save is in flight", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => {};
    const onSave = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "较宽" })).toBeEnabled();
    await user.click(view.getByRole("button", { name: "工作区" }));
    for (const name of ["名称", "端口", "监听地址", "忽略规则"]) {
      expect(view.getByRole("textbox", { name })).toBeDisabled();
    }
    finish();
    await waitFor(() => expect(view.getByRole("textbox", { name: "名称" })).toBeEnabled());
  });

  it("keeps typed text when a newer snapshot arrives", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.type(name, "x");
    view.rerender(<SessionTree workspace={{ ...workspace, name: "saved" }} />);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demox");
  });

  it("copies an untouched form from a newer snapshot", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    view.rerender(<SessionTree workspace={{ ...workspace, name: "saved" }} />);
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("saved");
  });

  it("shows the host warning on 工作区 and the width error on 预览", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree widthError="预览宽度未能写入配置" />);
    expect(within(view.container).getByRole("alert")).toHaveTextContent("预览宽度未能写入配置");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("非本机地址会把工作台暴露到网络上。重启 mino 后生效。")).toBeTruthy();
    expect(view.queryByRole("alert")).toBeNull();
  });

  it("drops the draft when the session goes inactive", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "x");
    view.rerender(<SessionTree active={false} />);
    view.rerender(<SessionTree active />);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");
    expect(view.getByRole("status")).toHaveTextContent(
      "保存后图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
    );
  });

  it("ignores a save that fails after the session goes inactive", async () => {
    const user = userEvent.setup();
    let finish: (error: Error) => void = () => {};
    const onSave = vi.fn(
      () =>
        new Promise<void>((_resolve, reject) => {
          finish = reject;
        }),
    );
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    view.rerender(<SessionTree active={false} onSave={onSave} />);
    finish(new Error("无法写入配置"));
    view.rerender(<SessionTree active onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");
    expect(view.getByRole("status")).not.toHaveTextContent("无法写入配置");
  });

  it("ignores a save that succeeds after the session goes inactive", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => {};
    const onSave = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    view.rerender(<SessionTree active={false} onSave={onSave} />);
    finish();
    view.rerender(<SessionTree active onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");
    expect(view.getByRole("status")).toHaveTextContent(
      "保存后图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
    );
  });

  it("hides the detail stack when concealed", () => {
    const view = render(<SessionTree concealed />);
    expect(view.queryByRole("radio", { name: "较宽" })).toBeNull();
    expect(view.container.querySelector("[hidden]")).toBeTruthy();
  });

  it("shows one caption under each current field and lays width out in a row", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    const group = view.getByRole("radiogroup", { name: "预览宽度" });
    expect(group.classList.contains("flex")).toBe(true);
    expect(group.classList.contains("flex-col")).toBe(false);
    for (const name of ["标宽", "较宽", "全宽"]) {
      const radio = within(group).getByRole("radio", { name });
      expect(radio).toBeTruthy();
      expect(radio.closest("label")?.classList.contains("mino-selected")).toBe(name === "较宽");
    }
    expect(view.getByText("立刻用于所有 Markdown 文件。")).toBeTruthy();

    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("命令中心里显示的工作区名。重启 mino 后生效。")).toBeTruthy();
    expect(view.getByText("0 到 65535。0 表示启动时自选。重启 mino 后生效。")).toBeTruthy();
    expect(view.getAllByText("非本机地址会把工作台暴露到网络上。重启 mino 后生效。")).toHaveLength(1);
    expect(view.getByText("每行一条 glob。空行会丢掉。重启 mino 后生效。")).toBeTruthy();
  });

  it("lists 模型 after 工作区 and keeps the key box empty", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree llm={emptyLLM} />);
    const preview = view.getByRole("button", { name: "预览" });
    const workspaceButton = view.getByRole("button", { name: "工作区" });
    const modelButton = view.getByRole("button", { name: "模型" });
    expect(
      preview.compareDocumentPosition(workspaceButton) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      workspaceButton.compareDocumentPosition(modelButton) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(preview).toHaveAttribute("aria-current", "true");

    await user.click(modelButton);
    expect(modelButton).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("heading", { name: "模型" })).toBeTruthy();
    const key = view.getByLabelText("API 密钥");
    expect(key).toHaveValue("");
    expect(key).toHaveAttribute("type", "password");
    expect(key).toHaveAttribute("autocomplete", "new-password");
    expect(view.getByText("未填写")).toBeTruthy();
    expect(view.queryByRole("button", { name: "清除密钥" })).toBeNull();
    expect(view.getByRole("status")).toHaveTextContent(modelIdle);
    expect(view.getByRole("radio", { name: "OpenAI" })).toBeChecked();
    expect(view.getByRole("radiogroup", { name: "协议" })).toBeTruthy();
    expect(view.getByText("这套连接在设置里的名字。")).toBeTruthy();
    expect(view.getByText("OpenAI 兼容填到 /v1。Anthropic 填源站根。")).toBeTruthy();
    expect(view.getByText("OpenAI 走 Chat Completions。Anthropic 走 Messages。")).toBeTruthy();
    expect(view.getByText("只写在本机。留空表示不修改。")).toBeTruthy();
    expect(view.getByText("每条包含模型 ID 和显示名。对话使用标为默认的那一条。")).toBeTruthy();
    for (const caption of [
      "这套连接在设置里的名字。",
      "OpenAI 兼容填到 /v1。Anthropic 填源站根。",
      "OpenAI 走 Chat Completions。Anthropic 走 Messages。",
      "只写在本机。留空表示不修改。",
      "每条包含模型 ID 和显示名。对话使用标为默认的那一条。",
    ]) {
      expect(view.getByText(caption).className).toContain("text-caption");
      expect(view.getByText(caption).className).toContain("text-muted");
    }
  });

  it("sends a typed key and shows the saved sentence", async () => {
    const user = userEvent.setup();
    const onSaveModel = vi.fn().mockResolvedValue(undefined);
    const view = render(<SessionTree llm={emptyLLM} onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.type(view.getByLabelText("API 密钥"), "sk-test");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSaveModel).toHaveBeenCalledWith({
      displayName: "",
      baseUrl: "",
      protocol: "openai-completions",
      defaultModel: "",
      models: [],
      apiKey: "sk-test",
    });
    expect(view.getByRole("status")).toHaveTextContent(modelSaved);
  });

  it("sends apiKey null when a configured key is cleared", async () => {
    const user = userEvent.setup();
    const onSaveModel = vi.fn().mockResolvedValue(undefined);
    const view = render(
      <SessionTree llm={{ ...emptyLLM, keyConfigured: true }} onSaveModel={onSaveModel} />,
    );
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(view.getByLabelText("API 密钥")).toHaveValue("");
    expect(view.getByText("已填写")).toBeTruthy();
    await user.click(view.getByRole("button", { name: "清除密钥" }));
    expect(view.queryByRole("button", { name: "清除密钥" })).toBeNull();
    expect(view.getByText("保存后删除密钥")).toBeTruthy();
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSaveModel).toHaveBeenCalledWith({
      displayName: "",
      baseUrl: "",
      protocol: "openai-completions",
      defaultModel: "",
      models: [],
      apiKey: null,
    });
  });

  it("omits apiKey when the key box stays blank", async () => {
    const user = userEvent.setup();
    const onSaveModel = vi.fn().mockResolvedValue(undefined);
    const view = render(<SessionTree llm={emptyLLM} onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSaveModel).toHaveBeenCalledWith({
      displayName: "",
      baseUrl: "",
      protocol: "openai-completions",
      defaultModel: "",
      models: [],
    });
    const sent = onSaveModel.mock.calls[0][0] as Record<string, unknown>;
    expect(sent).not.toHaveProperty("apiKey");
  });

  it("does not save a row that has only an id", async () => {
    const user = userEvent.setup();
    const onSaveModel = vi.fn().mockResolvedValue(undefined);
    const view = render(<SessionTree llm={emptyLLM} onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.click(view.getByRole("button", { name: "添加模型" }));
    await user.type(view.getByRole("textbox", { name: "模型 ID" }), "only-id");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(onSaveModel).not.toHaveBeenCalled();
    expect(view.getByRole("status")).toHaveTextContent("模型 ID 和名称都要填写");
  });

  it("selects the first model and moves the default when that row is deleted", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree llm={emptyLLM} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.click(view.getByRole("button", { name: "添加模型" }));
    expect(view.getByRole("radio", { name: "默认" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "添加模型" }));
    const radios = view.getAllByRole("radio", { name: "默认" });
    expect(radios[0]).toBeChecked();
    expect(radios[1]).not.toBeChecked();
    await user.click(view.getAllByRole("button", { name: "删除" })[0]);
    expect(view.getByRole("radio", { name: "默认" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "删除" }));
    expect(view.queryByRole("radio", { name: "默认" })).toBeNull();
  });

  it("keeps the model draft independent of the workspace draft", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree llm={{ ...emptyLLM, displayName: "conn" }} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.type(view.getByRole("textbox", { name: "显示名" }), "x");
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.type(view.getByRole("textbox", { name: "名称" }), "y");
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("connx");
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demoy");
  });

  it("resets the model draft only when the session goes inactive", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree llm={emptyLLM} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.type(view.getByRole("textbox", { name: "显示名" }), "x");
    view.rerender(<SessionTree active llm={emptyLLM} />);
    expect(view.getByRole("button", { name: "模型" })).toHaveAttribute("aria-current", "true");
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("x");

    view.rerender(<SessionTree active={false} llm={emptyLLM} />);
    view.rerender(<SessionTree active llm={emptyLLM} />);
    expect(view.getByRole("button", { name: "预览" })).toHaveAttribute("aria-current", "true");
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("");
    expect(view.getByRole("status")).toHaveTextContent(modelIdle);
  });

  it("keeps a typed model draft when a newer snapshot arrives", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree llm={{ ...emptyLLM, displayName: "conn" }} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.type(view.getByRole("textbox", { name: "显示名" }), "x");
    view.rerender(<SessionTree llm={{ ...emptyLLM, displayName: "saved" }} />);
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("connx");
  });

  it("copies an untouched model form from a newer snapshot", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree llm={{ ...emptyLLM, displayName: "conn" }} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    view.rerender(
      <SessionTree
        llm={{
          ...emptyLLM,
          displayName: "saved",
          baseUrl: "https://example.test/v1",
          protocol: "anthropic-messages",
          keyConfigured: true,
          models: [{ id: "a", name: "A" }],
          defaultModel: "a",
        }}
      />,
    );
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("saved");
    expect(view.getByRole("textbox", { name: "API 地址" })).toHaveValue("https://example.test/v1");
    expect(view.getByRole("radio", { name: "Anthropic" })).toBeChecked();
    expect(view.getByLabelText("API 密钥")).toHaveValue("");
    expect(view.getByText("已填写")).toBeTruthy();
    expect(view.getByRole("textbox", { name: "模型 ID" })).toHaveValue("a");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("A");
    expect(view.getByRole("radio", { name: "默认" })).toBeChecked();
  });

  it("shows a model load error only on 模型", async () => {
    const user = userEvent.setup();
    const onLLMRetry = vi.fn();
    const view = render(
      <SessionTree llm={null} llmError="无法读取模型配置" onLLMRetry={onLLMRetry} />,
    );
    expect(view.queryByRole("alert")).toBeNull();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");
    expect(view.queryByText("无法读取模型配置")).toBeNull();
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(view.getByRole("alert")).toHaveTextContent("无法读取模型配置");
    expect(view.queryByRole("textbox", { name: "显示名" })).toBeNull();
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(onLLMRetry).toHaveBeenCalledOnce();
  });

  it("keeps the model draft when a save fails after a newer snapshot arrives", async () => {
    const user = userEvent.setup();
    let rejectSave: (error: Error) => void = () => {};
    const onSaveModel = vi.fn(
      () =>
        new Promise<void>((_resolve, reject) => {
          rejectSave = reject;
        }),
    );
    const view = render(<SessionTree onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.type(view.getByRole("textbox", { name: "显示名" }), "Mine");
    await user.type(view.getByLabelText("API 密钥"), "sk-secret");
    await user.click(view.getByRole("button", { name: "保存" }));
    view.rerender(
      <SessionTree
        llm={{ ...emptyLLM, displayName: "server", keyConfigured: true }}
        onSaveModel={onSaveModel}
      />,
    );
    rejectSave(new Error("无法写入配置"));
    await waitFor(() => expect(view.getByRole("status")).toHaveTextContent("无法写入配置"));
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("Mine");
    expect(view.getByLabelText("API 密钥")).toHaveValue("sk-secret");
  });

  it("shows the model save error message", async () => {
    const user = userEvent.setup();
    const onSaveModel = vi.fn().mockRejectedValue(new Error("显示名不能为空"));
    const view = render(<SessionTree onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(view.getByRole("status")).toHaveTextContent("显示名不能为空");
  });

  it("disables only the model controls while a model save is in flight", async () => {
    const user = userEvent.setup();
    let finish: () => void = () => {};
    const onSaveModel = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve;
        }),
    );
    const view = render(<SessionTree onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.click(view.getByRole("button", { name: "添加模型" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(view.getByRole("textbox", { name: "显示名" })).toBeDisabled();
    expect(view.getByRole("textbox", { name: "API 地址" })).toBeDisabled();
    expect(view.getByRole("radio", { name: "OpenAI" })).toBeDisabled();
    expect(view.getByRole("radio", { name: "Anthropic" })).toBeDisabled();
    expect(view.getByLabelText("API 密钥")).toBeDisabled();
    expect(view.getByRole("textbox", { name: "模型 ID" })).toBeDisabled();
    expect(view.getByRole("textbox", { name: "名称" })).toBeDisabled();
    expect(view.getByRole("radio", { name: "默认" })).toBeDisabled();
    expect(view.getByRole("button", { name: "删除" })).toBeDisabled();
    expect(view.getByRole("button", { name: "添加模型" })).toBeDisabled();
    expect(view.getByRole("button", { name: "保存" })).toBeDisabled();

    await user.click(view.getByRole("button", { name: "预览" }));
    expect(view.getByRole("radio", { name: "较宽" })).toBeEnabled();
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("textbox", { name: "名称" })).toBeEnabled();
    expect(view.getByRole("button", { name: "保存" })).toBeEnabled();
    finish();
    await user.click(view.getByRole("button", { name: "模型" }));
    await waitFor(() => expect(view.getByRole("textbox", { name: "显示名" })).toBeEnabled());
  });

  it("ignores a model save that fails after the session goes inactive", async () => {
    const user = userEvent.setup();
    let finish: (error: Error) => void = () => {};
    const onSaveModel = vi.fn(
      () =>
        new Promise<void>((_resolve, reject) => {
          finish = reject;
        }),
    );
    const view = render(<SessionTree onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    view.rerender(<SessionTree active={false} onSaveModel={onSaveModel} />);
    finish(new Error("显示名不能为空"));
    view.rerender(<SessionTree active onSaveModel={onSaveModel} />);
    await user.click(view.getByRole("button", { name: "模型" }));
    expect(view.getByRole("textbox", { name: "显示名" })).toHaveValue("");
    expect(view.getByRole("status")).not.toHaveTextContent("显示名不能为空");
    expect(view.getByRole("status")).toHaveTextContent(modelIdle);
  });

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

  it("centers a reading column whose max width is 800px", () => {
    const view = render(<SessionTree />);
    const title = view.getByRole("heading", { name: "预览" });
    expect(title.className).toContain("text-prose");
    expect(title.className).toContain("font-semibold");
    const column = title.parentElement;
    expect(column?.className).toContain("@container");
    expect(column?.className).toContain("mx-auto");
    expect(column?.className).toContain("w-[min(800px,calc(100%-48px))]");
    expect(column?.className).toContain("text-ui");
  });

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

  it("saves the fulltext fields with the workspace draft", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("保存后生效")).toBeTruthy();

    const toggle = view.getByRole("checkbox", { name: "全文搜索" });
    expect(toggle).not.toBeChecked();
    await user.click(toggle);
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() =>
      expect(saves).toEqual([
        {
          name: "demo",
          port: 9,
          host: "127.0.0.1",
          ignore: ["tmp/**"],
          fulltextIndex: true,
          fulltextMaxFileBytes: 4194304,
          fulltextMaxTotalBytes: 209715200,
        },
      ]),
    );
    expect(view.getByRole("status")).toHaveTextContent(
      "已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。",
    );
  });

  it("shows the saved sentence when only legacy fields change", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent(
        "已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。",
      ),
    );
  });

  it("rejects an out-of-range fulltext limit locally", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    const field = view.getByRole("textbox", { name: "单文件上限" });
    await user.clear(field);
    await user.type(field, "1024");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(view.getByRole("status")).toHaveTextContent(
      "单文件索引上限须为 65536 到 268435456 的整数",
    );
    expect(saves).toHaveLength(0);
  });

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

  it("shows the icon group after 服务 with its mode and captions", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const iconSection = view.getByText("图标").closest("section");
    expect(iconSection).not.toBeNull();
    const service = view.getByText("服务").closest("section");
    const ignore = view.getByText("忽略规则").closest("section");
    expect(service).not.toBeNull();
    expect(ignore).not.toBeNull();
    expect(
      service!.compareDocumentPosition(iconSection!) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      iconSection!.compareDocumentPosition(ignore!) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(view.getByRole("radio", { name: "跟随名称" })).toBeChecked();
    expect(view.getByRole("radio", { name: "自定义" })).not.toBeChecked();
    expect(
      view.getByText(
        "保存后立即用于这个工作区的标签页和安装入口。名称的修改仍在重启后生效，跟随名称的图标也会一起更新。",
      ),
    ).toBeTruthy();
    expect(
      view.getByText("已安装的桌面入口可能仍显示旧图标，移除后重新安装可以更新。"),
    ).toBeTruthy();
  });

  it("saves the icon color and glyph picked from the default mode", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByRole("button", { name: "靛蓝" })).toHaveAttribute("aria-pressed", "true");
    await user.click(view.getByRole("button", { name: "靛蓝" }));
    expect(view.getByRole("radio", { name: "自定义" })).toBeChecked();
    expect(view.getByRole("textbox", { name: "图标文字" })).toHaveValue("DE");
    await user.click(view.getByRole("button", { name: "终端" }));
    expect(view.getByRole("button", { name: "终端" })).toHaveAttribute("aria-pressed", "true");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(saves).toHaveLength(1));
    expect(saves[0].icon).toEqual({
      mode: "custom",
      color: "indigo",
      glyph: "terminal-window",
    });
  });

  it("selects a glyph from the default mode with the current color", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "代码" }));
    expect(view.getByRole("radio", { name: "自定义" })).toBeChecked();
    expect(view.getByRole("button", { name: "靛蓝" })).toHaveAttribute("aria-pressed", "true");
    expect(view.getByRole("button", { name: "代码" })).toHaveAttribute("aria-pressed", "true");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(saves).toHaveLength(1));
    expect(saves[0].icon).toEqual({ mode: "custom", color: "indigo", glyph: "code" });
  });

  it("seeds custom mode from the current effective icon", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("radio", { name: "自定义" }));
    expect(view.getByRole("radio", { name: "自定义" })).toBeChecked();
    expect(view.getByRole("button", { name: "靛蓝" })).toHaveAttribute("aria-pressed", "true");
    expect(view.getByRole("textbox", { name: "图标文字" })).toHaveValue("DE");
  });

  it("omits the icon from a workspace save when it was not edited", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(saves).toHaveLength(1));
    expect(saves[0]).not.toHaveProperty("icon");
  });

  it("shows the invalid icon text error and blocks the save", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("radio", { name: "自定义" }));
    const text = view.getByRole("textbox", { name: "图标文字" });
    await user.clear(text);
    await user.type(text, "A<");
    expect(view.getByText(ICON_TEXT_ERROR)).toBeTruthy();
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(saves).toHaveLength(0);

    await user.clear(text);
    await user.type(text, "ABC");
    expect(view.getByText(ICON_TEXT_ERROR)).toBeTruthy();
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(saves).toHaveLength(0);
  });

  it("keeps shuffle and restore default as draft-only actions", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn().mockResolvedValue(undefined);
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "换一个" }));
    expect(onSave).not.toHaveBeenCalled();
    expect(view.getByRole("radio", { name: "自定义" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "恢复默认" }));
    expect(onSave).not.toHaveBeenCalled();
    expect(view.getByRole("radio", { name: "跟随名称" })).toBeChecked();
  });

  it("saves returning to auto after a custom edit", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "代码" }));
    expect(view.getByRole("radio", { name: "自定义" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "恢复默认" }));
    expect(view.getByRole("radio", { name: "跟随名称" })).toBeChecked();
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(saves).toHaveLength(1));
    expect(saves[0].icon).toEqual({ mode: "auto" });
  });

  it("keeps an edited icon draft when a stale current icon arrives", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const onSave = async (body: WorkspaceSave) => {
      saves.push(body);
    };
    const view = render(<SessionTree onSave={onSave} />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    await user.click(view.getByRole("button", { name: "代码" }));
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(saves).toHaveLength(1));
    view.rerender(
      <SessionTree
        onSave={onSave}
        iconData={{ ...iconData, current: { ...iconCurrent, version: "v1-stale" } }}
      />,
    );
    expect(view.getByRole("radio", { name: "自定义" })).toBeChecked();
    expect(view.getByRole("button", { name: "代码" })).toHaveAttribute("aria-pressed", "true");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(saves).toHaveLength(2));
    expect(saves[1].icon).toEqual({ mode: "custom", color: "indigo", glyph: "code" });
  });

  it("shows the icon load error with a retry", async () => {
    const user = userEvent.setup();
    const onIconRetry = vi.fn();
    const view = render(
      <SessionTree
        iconData={{
          current: null,
          catalog: null,
          error: "无法读取图标设置",
          onRetry: onIconRetry,
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("无法读取图标设置")).toBeTruthy();
    await user.click(view.getByRole("button", { name: "重试" }));
    expect(onIconRetry).toHaveBeenCalledOnce();
  });

  it("shows the icon loading sentence and disables editing while it loads", async () => {
    const user = userEvent.setup();
    const view = render(
      <SessionTree
        iconData={{ current: null, catalog: null, error: null, onRetry: () => {} }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("正在读取图标设置…")).toBeTruthy();
    expect(view.getByRole("radio", { name: "跟随名称" })).toBeDisabled();
    expect(view.getByRole("textbox", { name: "图标文字" })).toBeDisabled();
    expect(view.getByRole("button", { name: "换一个" })).toBeDisabled();
    expect(view.getByRole("button", { name: "恢复默认" })).toBeDisabled();
  });

  it("previews unsaved icon choices at every size", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("大预览")).toBeTruthy();
    expect(view.getByText("16px")).toBeTruthy();
    expect(view.getByText("32px")).toBeTruthy();
    expect(view.getByText("桌面")).toBeTruthy();
    const big = view.getByAltText("大预览");
    const tab16 = view.getByAltText("16px");
    const tab32 = view.getByAltText("32px");
    const desktop = view.getByAltText("桌面");
    expect(big.getAttribute("src")).toContain("mode=auto");
    expect(big.getAttribute("src")).toContain("variant=app");
    expect(tab16.getAttribute("src")).toContain("variant=tab");
    expect(tab32.getAttribute("src")).toContain("variant=tab");
    expect(desktop.getAttribute("src")).toContain("variant=app");
    expect(big.getAttribute("src")).toBe(desktop.getAttribute("src"));

    await user.click(view.getByRole("button", { name: "靛蓝" }));
    expect(tab16.getAttribute("src")).toContain("mode=custom");
    expect(tab16.getAttribute("src")).toContain("color=indigo");
    expect(tab16.getAttribute("src")).toContain("text=DE");
    await user.click(view.getByRole("button", { name: "石板" }));
    expect(big.getAttribute("src")).toContain("color=slate");
    expect(big.getAttribute("src")).toContain("text=DE");
    await user.click(view.getByRole("button", { name: "终端" }));
    expect(big.getAttribute("src")).toContain("glyph=terminal-window");
    expect(big.getAttribute("src")).not.toContain("text=");

    const text = view.getByRole("textbox", { name: "图标文字" });
    await user.clear(text);
    await user.type(text, "AB");
    expect(tab32.getAttribute("src")).toContain("text=AB");
    expect(tab32.getAttribute("src")).not.toContain("glyph=");
  });
});
