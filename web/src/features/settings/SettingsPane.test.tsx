import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { WorkspaceConfig } from "../../lib/api";
import { SettingsPane } from "./SettingsPane";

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

function renderPane(overrides: Partial<Parameters<typeof SettingsPane>[0]> = {}) {
  const onPreviewWidthChange = vi.fn();
  const onRetry = vi.fn();
  const onSave = vi.fn().mockResolvedValue(undefined);
  const view = render(
    <SettingsPane
      previewWidth="wide"
      onPreviewWidthChange={onPreviewWidthChange}
      widthError={null}
      workspace={workspace}
      loadError={null}
      onRetry={onRetry}
      onSave={onSave}
      {...overrides}
    />,
  );
  return { view, onPreviewWidthChange, onRetry, onSave };
}

describe("SettingsPane", () => {
  it("shows a retry and no inputs when config has not loaded", () => {
    const { view, onRetry } = renderPane({
      workspace: null,
      loadError: "无法读取配置",
    });
    expect(view.getByRole("alert")).toHaveTextContent("无法读取配置");
    expect(view.queryByRole("textbox", { name: "名称" })).toBeNull();
    view.getByRole("button", { name: "重试" }).click();
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("updates width immediately and saves only workspace fields", async () => {
    const user = userEvent.setup();
    const { view, onPreviewWidthChange, onSave } = renderPane();
    await user.click(view.getByRole("radio", { name: "全宽" }));
    expect(onPreviewWidthChange).toHaveBeenCalledWith("full");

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
    const { view } = renderPane({ onSave });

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
    const { view } = renderPane({ onSave });
    await user.click(view.getByRole("button", { name: "保存" }));
    for (const name of ["名称", "端口", "监听地址", "忽略规则"]) {
      expect(view.getByRole("textbox", { name })).toBeDisabled();
    }
    expect(view.getByRole("radio", { name: "较宽" })).toBeEnabled();
    finish();
    await waitFor(() => expect(view.getByRole("textbox", { name: "名称" })).toBeEnabled());
  });

  it("shows the host warning and the width error", () => {
    const { view } = renderPane({ widthError: "预览宽度未能写入配置" });
    expect(view.getByText("非本机地址会把工作台暴露到网络上。")).toBeTruthy();
    expect(within(view.container).getByRole("alert")).toHaveTextContent(
      "预览宽度未能写入配置",
    );
  });
});
