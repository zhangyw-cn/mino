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

  it("keeps the settings gear inside a centered 16 box", () => {
    const entry = source.slice(source.indexOf("settings:"));
    const start = entry.indexOf('"');
    const end = entry.indexOf('"', start + 1);
    const d = entry.slice(start + 1, end);
    const nums = [...d.matchAll(/[ML]\s*([-\d.]+)\s+([-\d.]+)/g)].map((match) => [
      Number(match[1]),
      Number(match[2]),
    ]);
    expect(nums.length).toBeGreaterThan(8);
    const xs = nums.map((point) => point[0]);
    const ys = nums.map((point) => point[1]);
    const minX = Math.min(...xs);
    const maxX = Math.max(...xs);
    const minY = Math.min(...ys);
    const maxY = Math.max(...ys);
    expect(minX).toBeGreaterThanOrEqual(1.5);
    expect(minY).toBeGreaterThanOrEqual(1.5);
    expect(maxX).toBeLessThanOrEqual(14.5);
    expect(maxY).toBeLessThanOrEqual(14.5);
    expect((minX + maxX) / 2).toBeCloseTo(8, 1);
    expect((minY + maxY) / 2).toBeCloseTo(8, 1);
    expect(Math.abs(maxX - minX - (maxY - minY))).toBeLessThan(0.2);
  });
});
