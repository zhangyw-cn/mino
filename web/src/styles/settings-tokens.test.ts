// @vitest-environment node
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
