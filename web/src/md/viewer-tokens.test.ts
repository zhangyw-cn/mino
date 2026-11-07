// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./viewer.css", import.meta.url), "utf8");

describe("viewer tokens", () => {
  it("uses semantic tokens and the prose scale", () => {
    expect(css).toContain("font-size: var(--mino-text-prose)");
    expect(css).toContain("line-height: var(--mino-leading-prose)");
    expect(css).toContain("font-size: 32px");
    expect(css).toContain("font-size: 24px");
    expect(css).toContain("font-size: 20px");
    expect(css).toContain("font-size: 16px");
    expect(css).toContain("var(--mino-bg-subtle)");
    expect(css).toContain("var(--mino-accent)");
    expect(css).toContain("var(--mino-scrim-strong)");
    expect(css).toContain("var(--mino-banner-bg)");
    expect(css).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    expect(css).not.toContain("rgb(");
    expect(css).not.toContain("hsl(");
    expect(css).toContain("padding: 24px 32px 56px");
    expect(css).toContain("max-width: 960px");
  });
});
