// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./viewer.css", import.meta.url), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function rule(selector: string): string {
  const pattern = new RegExp(
    `(?:^|[{}])\\s*${escapeRegExp(selector)}\\s*\\{([^}]*)\\}`,
  );
  const match = pattern.exec(css);
  if (!match) throw new Error(`missing ${selector}`);
  return match[1];
}

describe("front matter card styles", () => {
  it("uses semantic tokens", () => {
    expect(rule(".markdown-body .frontmatter")).toContain("background: var(--mino-bg-subtle)");
    expect(rule(".markdown-body .frontmatter")).toContain(
      "border: 1px solid var(--mino-border-muted)",
    );
    expect(rule(".markdown-body .frontmatter-fields")).toContain("gap: var(--mino-space-1)");
    expect(rule(".markdown-body .frontmatter-field")).toContain(
      "grid-template-columns: minmax(4rem, 12rem) minmax(0, 1fr)",
    );
    expect(rule(".markdown-body .frontmatter-field")).toContain("gap: var(--mino-space-3)");
    expect(rule(".markdown-body .frontmatter-key")).toContain("color: var(--mino-fg-muted)");
    expect(rule(".markdown-body .frontmatter-key")).toContain(
      "font-size: var(--mino-text-ui)",
    );
    expect(rule(".markdown-body .frontmatter-value")).toContain(
      "font-size: var(--mino-text-prose)",
    );
    expect(rule(".markdown-body .frontmatter-nested")).toContain(
      "font-size: var(--mino-text-ui)",
    );
    expect(rule(".markdown-body .frontmatter-tag")).toContain(
      "border: 1px solid var(--mino-border-muted)",
    );
  });

  it("wraps long keys without widening the card", () => {
    const key = rule(".markdown-body .frontmatter-key");
    expect(key).toContain("min-width: 0");
    expect(key).toContain("overflow-wrap: anywhere");
    expect(key).toContain("white-space: pre-wrap");
    expect(rule(".markdown-body .frontmatter-field")).toContain(
      "grid-template-columns: minmax(4rem, 12rem) minmax(0, 1fr)",
    );
  });
});
