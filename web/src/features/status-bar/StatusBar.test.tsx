import { cleanup, render, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { previewWidthMessage } from "../../lib/preview-width";
import { StatusBar } from "./StatusBar";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("StatusBar", () => {
  it("posts the width message and does not touch localStorage", async () => {
    const user = userEvent.setup();
    const getItem = vi.fn();
    vi.stubGlobal("localStorage", {
      getItem,
      setItem: vi.fn(),
      removeItem: vi.fn(),
    });

    const postMessage = vi.fn();
    const onPreviewWidthChange = vi.fn();
    const view = render(
      <StatusBar
        currentPath="docs/sample.md"
        previewWidth="wide"
        widthError="预览宽度未能写入配置"
        quickOpenOpen={false}
        onPreviewWidthChange={onPreviewWidthChange}
        getPreviewWindow={() => ({ postMessage }) as unknown as Window}
      />,
    );

    const trigger = within(view.container).getByRole("button", { name: "较宽" });
    expect(trigger.getAttribute("title")).toBe("预览宽度未能写入配置");
    await user.click(trigger);
    await user.click(within(view.container).getByRole("menuitemradio", { name: "全宽" }));

    expect(getItem).not.toHaveBeenCalled();
    expect(onPreviewWidthChange).toHaveBeenCalledWith("full");
    expect(postMessage).toHaveBeenCalledWith(
      previewWidthMessage("full"),
      window.location.origin,
    );
  });

  it("omits the width title when there is no error", () => {
    const view = render(
      <StatusBar
        currentPath="docs/sample.md"
        previewWidth="wide"
        widthError={null}
        quickOpenOpen={false}
        onPreviewWidthChange={() => {}}
        getPreviewWindow={() => null}
      />,
    );
    expect(
      within(view.container).getByRole("button", { name: "较宽" }).getAttribute("title"),
    ).toBeNull();
  });

  it("uses Dark Modern shell colors and forbids Default Dark+ blue", async () => {
    const user = userEvent.setup();
    const view = render(
      <StatusBar
        currentPath="docs/sample.md"
        previewWidth="wide"
        widthError={null}
        quickOpenOpen={false}
        onPreviewWidthChange={() => {}}
        getPreviewWindow={() => null}
      />,
    );
    const footer = view.container.querySelector("footer");
    expect(footer).toBeTruthy();
    const cls = footer!.className;
    expect(cls).toContain("bg-canvas");
    expect(cls).toContain("text-fg");
    expect(cls).toContain("border-t");
    expect(cls).toContain("border-split");
    expect(cls).toContain("h-status");
    expect(cls.toLowerCase()).not.toContain("007acc");
    expect(cls).not.toContain("text-white");

    const trigger = within(view.container).getByRole("button", { name: "较宽" });
    expect(trigger.className).toContain("mino-status-chip");
    expect(trigger.className).not.toContain("hover:bg-white/15");

    await user.click(trigger);
    const menu = within(view.container).getByRole("menu");
    expect(menu.className).toContain("bg-overlay");
    expect(menu.className).toContain("text-fg");
    expect(menu.className).toContain("rounded-control");
    expect(menu.className).toContain("shadow-overlay");
    const item = within(view.container).getByRole("menuitemradio", { name: "标宽" });
    expect(item.className).toContain("mino-list-row");
    expect(item.className).toContain("h-row");
    expect(item.className).not.toContain("hover:bg-[#2a2d2e]");
  });

  it("hides width control for non-markdown but keeps the 22px bar", () => {
    const view = render(
      <StatusBar
        currentPath="apps/hello.html"
        previewWidth="wide"
        widthError={null}
        quickOpenOpen={false}
        onPreviewWidthChange={() => {}}
        getPreviewWindow={() => null}
      />,
    );
    const footer = view.container.querySelector("footer");
    expect(footer).toBeTruthy();
    expect(footer!.className).toContain("h-status");
    expect(within(view.container).queryByRole("button", { name: "较宽" })).toBeNull();
  });

  it("marks the current width and closes the menu on Escape", async () => {
    const user = userEvent.setup();
    const view = render(
      <StatusBar
        currentPath="docs/sample.md"
        previewWidth="wide"
        widthError={null}
        quickOpenOpen={false}
        onPreviewWidthChange={() => {}}
        getPreviewWindow={() => null}
      />,
    );

    await user.click(within(view.container).getByRole("button", { name: "较宽" }));
    const current = within(view.container).getByRole("menuitemradio", {
      name: "较宽",
    });
    expect(current.getAttribute("aria-checked")).toBe("true");
    expect(current.textContent).toContain("✓");

    await user.keyboard("{Escape}");
    expect(within(view.container).queryByRole("menu")).toBeNull();
  });

  it("leaves the width menu open while Quick Open is open", async () => {
    const user = userEvent.setup();
    const view = render(
      <StatusBar
        currentPath="docs/sample.md"
        previewWidth="wide"
        widthError={null}
        quickOpenOpen
        onPreviewWidthChange={() => {}}
        getPreviewWindow={() => null}
      />,
    );

    await user.click(within(view.container).getByRole("button", { name: "较宽" }));
    await user.keyboard("{Escape}");
    expect(within(view.container).getByRole("menu")).toBeTruthy();
  });
});
