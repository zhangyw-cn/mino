import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { WorkspaceConfig } from "../../lib/api";
import { SettingsCategoryList } from "./SettingsCategoryList";
import { SettingsDetail } from "./SettingsDetail";
import { SettingsSession } from "./SettingsSession";

const workspace: WorkspaceConfig = {
  name: "demo",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "wide",
};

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
}: {
  active?: boolean;
  workspace?: WorkspaceConfig | null;
  loadError?: string | null;
  widthError?: string | null;
  concealed?: boolean;
  onPreviewWidthChange?: (width: "standard" | "wide" | "full") => void;
  onRetry?: () => void;
  onSave?: () => Promise<void>;
}) {
  return (
    <SettingsSession
      active={active}
      workspace={snapshot}
      loadError={loadError}
      onRetry={onRetry}
      onSave={onSave}
    >
      <SettingsCategoryList />
      <SettingsDetail
        previewWidth="wide"
        onPreviewWidthChange={onPreviewWidthChange}
        widthError={widthError}
        concealed={concealed}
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
    });
    expect(view.getByRole("status")).toHaveTextContent("已保存。重启 mino 后生效。");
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
    });
    expect(view.getByRole("status")).toHaveTextContent("监听地址不能为空");
    expect(view.getByRole("textbox", { name: "名称" })).toHaveValue("demo");

    await user.type(view.getByRole("textbox", { name: "名称" }), "x");
    expect(view.getByRole("status")).toHaveTextContent(
      "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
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
    expect(view.getByText("非本机地址会把工作台暴露到网络上。")).toBeTruthy();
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
      "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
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
      "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。",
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
    expect(view.getByText("命令中心里显示的工作区名。")).toBeTruthy();
    expect(view.getByText("0 到 65535。0 表示启动时自选。")).toBeTruthy();
    expect(view.getAllByText("非本机地址会把工作台暴露到网络上。")).toHaveLength(1);
    expect(view.getByText("每行一条 glob。空行会丢掉。")).toBeTruthy();
  });
});
