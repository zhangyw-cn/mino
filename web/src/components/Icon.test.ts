// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const source = readFileSync(new URL("./Icon.tsx", import.meta.url), "utf8");

describe("Icon fills", () => {
  it("reads file-type color from tokens", () => {
    expect(source).toContain('folder: "var(--mino-icon-folder)"');
    expect(source).toContain('"folder-open": "var(--mino-icon-folder)"');
    expect(source).toContain('file: "var(--mino-icon-file)"');
    expect(source).toContain('"file-html": "var(--mino-icon-html)"');
    expect(source).toContain('"file-md": "var(--mino-icon-md)"');
    expect(source).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
  });

  it("draws a currentColor settings gear", () => {
    const entry = source.slice(source.indexOf("settings:"));
    expect(entry.startsWith('settings: "')).toBe(true);
    expect(entry.slice(0, entry.indexOf("\n"))).not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
  });
});
