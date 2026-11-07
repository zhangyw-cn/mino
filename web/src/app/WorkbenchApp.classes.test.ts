// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const source = readFileSync(new URL("./WorkbenchApp.tsx", import.meta.url), "utf8");

describe("WorkbenchApp classes", () => {
  it("uses token utilities for chrome size and color", () => {
    expect(source).toContain("h-titlebar");
    expect(source).toContain("w-activity");
    expect(source).toContain("h-activity");
    expect(source).toContain("h-header");
    expect(source).toContain("h-control");
    expect(source).toContain("bg-canvas");
    expect(source).toContain("bg-subtle");
    expect(source).toContain("border-split");
    expect(source).toContain("border-accent");
    expect(source).toContain("text-strong");
    expect(source).toContain("bg-banner");
    expect(source).toContain("text-banner-fg");
    expect(source).toContain("var(--mino-height-activity)");
    expect(source).toContain("var(--mino-sidebar-width)");
    expect(source).toContain('size={20}');
    expect(source).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    expect(source).not.toContain("data-theme");
  });
});
