// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./viewer.css", import.meta.url), "utf8");

function rule(selector: string): string {
  const start = css.indexOf(selector);
  if (start < 0) throw new Error(`missing ${selector}`);
  const open = css.indexOf("{", start);
  const close = css.indexOf("}", open);
  return css.slice(open + 1, close);
}

describe("front matter card styles", () => {
  it("uses semantic tokens", () => {
    expect(rule(".markdown-body .frontmatter {")).toContain("background: var(--mino-bg-subtle)");
    expect(rule(".markdown-body .frontmatter {")).toContain(
      "border: 1px solid var(--mino-border-muted)",
    );
    expect(rule(".markdown-body .frontmatter-key {")).toContain("color: var(--mino-fg-muted)");
    expect(rule(".markdown-body .frontmatter-key {")).toContain(
      "font-size: var(--mino-text-ui)",
    );
    expect(rule(".markdown-body .frontmatter-value {")).toContain(
      "font-size: var(--mino-text-prose)",
    );
    expect(rule(".markdown-body .frontmatter-tag {")).toContain(
      "border: 1px solid var(--mino-border-muted)",
    );
  });
});
