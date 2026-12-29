import { describe, expect, it } from "vitest";
import type { IconCatalog, IconState } from "../../lib/api";
import {
  ICON_TEXT_ERROR,
  iconDraftFromState,
  iconPreviewHref,
  isIconTextValid,
  shuffleIconDraft,
  toWorkspaceIcon,
} from "./icon-draft";

const catalog: IconCatalog = {
  colors: [
    { id: "indigo", label: "靛蓝", value: "#3730A3" },
    { id: "slate", label: "石板", value: "#334155" },
  ],
  glyphs: [
    { id: "terminal-window", label: "终端窗口", path: "M0 0" },
    { id: "code", label: "代码", path: "M0 0" },
  ],
};

const autoState: IconState = {
  version: "v1",
  mode: "auto",
  color: "indigo",
  mark: { kind: "text", value: "DE" },
  rasters: [],
  manifestHref: "/manifest.webmanifest?v=test",
};

const customState: IconState = {
  version: "v2",
  mode: "custom",
  color: "indigo",
  mark: { kind: "glyph", value: "terminal-window" },
  rasters: [],
  manifestHref: "/manifest.webmanifest?v=test",
};

describe("icon draft helpers", () => {
  it("exports the text error sentence", () => {
    expect(ICON_TEXT_ERROR).toBe("图标文字须为 1–2 个字母或数字");
  });

  it("accepts only one or two Unicode letters or numbers", () => {
    expect(isIconTextValid("M")).toBe(true);
    expect(isIconTextValid("人员")).toBe(true);
    expect(isIconTextValid("A1")).toBe(true);
    expect(isIconTextValid("A ")).toBe(false);
    expect(isIconTextValid("ABC")).toBe(false);
    expect(isIconTextValid("🙂")).toBe(false);
  });

  it("maps an icon state to a draft", () => {
    expect(iconDraftFromState(autoState)).toEqual({ mode: "auto" });
    expect(iconDraftFromState(customState)).toEqual({
      mode: "custom",
      color: "indigo",
      mark: { kind: "glyph", value: "terminal-window" },
    });
  });

  it("converts a custom glyph draft to the PATCH shape", () => {
    expect(
      toWorkspaceIcon({
        mode: "custom",
        color: "indigo",
        mark: { kind: "glyph", value: "terminal-window" },
      }),
    ).toEqual({ mode: "custom", color: "indigo", glyph: "terminal-window" });
    expect(toWorkspaceIcon({ mode: "auto" })).toEqual({ mode: "auto" });
  });

  it("converts a custom text draft to the PATCH shape", () => {
    expect(
      toWorkspaceIcon({
        mode: "custom",
        color: "indigo",
        mark: { kind: "text", value: "M" },
      }),
    ).toEqual({ mode: "custom", color: "indigo", text: "M" });
  });

  it("a text draft keeps its text and only changes color when shuffled", () => {
    const got = shuffleIconDraft(
      { mode: "custom", color: "indigo", mark: { kind: "text", value: "M" } },
      catalog,
      () => 0,
    );
    expect(got.mode).toBe("custom");
    if (got.mode !== "custom") throw new Error("expected a custom draft");
    expect(got.mark).toEqual({ kind: "text", value: "M" });
    expect(got.color).not.toBe("indigo");
  });

  it("shuffles a glyph draft to another color and glyph", () => {
    const got = shuffleIconDraft(
      {
        mode: "custom",
        color: "indigo",
        mark: { kind: "glyph", value: "terminal-window" },
      },
      catalog,
      () => 0,
    );
    expect(got).toEqual({
      mode: "custom",
      color: "slate",
      mark: { kind: "glyph", value: "code" },
    });
  });

  it("shuffles the default mode into a custom glyph draft", () => {
    const got = shuffleIconDraft({ mode: "auto" }, catalog, () => 0);
    expect(got).toEqual({
      mode: "custom",
      color: "indigo",
      mark: { kind: "glyph", value: "terminal-window" },
    });
  });

  it("keeps the only choice when the catalog cannot avoid the current value", () => {
    const singleCatalog: IconCatalog = {
      colors: [catalog.colors[0]],
      glyphs: [catalog.glyphs[0]],
    };
    expect(
      shuffleIconDraft(
        {
          mode: "custom",
          color: "indigo",
          mark: { kind: "glyph", value: "terminal-window" },
        },
        singleCatalog,
        () => 0.5,
      ),
    ).toEqual({
      mode: "custom",
      color: "indigo",
      mark: { kind: "glyph", value: "terminal-window" },
    });
  });

  it("builds preview URLs for auto and custom drafts", () => {
    expect(iconPreviewHref({ mode: "auto" }, "tab")).toBe(
      "/api/icon/preview.svg?mode=auto&variant=tab",
    );
    expect(iconPreviewHref({ mode: "auto" }, "app")).toBe(
      "/api/icon/preview.svg?mode=auto&variant=app",
    );
    expect(
      iconPreviewHref(
        {
          mode: "custom",
          color: "indigo",
          mark: { kind: "glyph", value: "terminal-window" },
        },
        "app",
      ),
    ).toBe(
      "/api/icon/preview.svg?mode=custom&color=indigo&glyph=terminal-window&variant=app",
    );
    expect(
      iconPreviewHref(
        { mode: "custom", color: "indigo", mark: { kind: "text", value: "M" } },
        "tab",
      ),
    ).toBe("/api/icon/preview.svg?mode=custom&color=indigo&text=M&variant=tab");
  });

  it("has no preview URL for an invalid custom text draft", () => {
    expect(
      iconPreviewHref(
        { mode: "custom", color: "indigo", mark: { kind: "text", value: "A<" } },
        "tab",
      ),
    ).toBeNull();
    expect(
      iconPreviewHref(
        { mode: "custom", color: "indigo", mark: { kind: "text", value: "" } },
        "app",
      ),
    ).toBeNull();
  });
});
