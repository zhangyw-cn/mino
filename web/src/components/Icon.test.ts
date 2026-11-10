// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const source = readFileSync(new URL("./Icon.tsx", import.meta.url), "utf8");

function pathPoints(d: string): number[][] {
  const tokens = d.match(/[a-zA-Z]|[-+]?(?:\d*\.\d+|\d+)(?:e[-+]?\d+)?/g);
  if (!tokens) return [];
  let index = 0;
  let command = "";
  let x = 0;
  let y = 0;
  let startX = 0;
  let startY = 0;
  const points: number[][] = [];
  const isCommand = (token: string) => /^[a-zA-Z]$/.test(token);
  const read = () => Number(tokens[index++]);

  while (index < tokens.length) {
    if (isCommand(tokens[index])) command = tokens[index++];
    const relative = command === command.toLowerCase();
    const op = command.toUpperCase();
    if (op === "Z") {
      x = startX;
      y = startY;
      points.push([x, y]);
      continue;
    }
    if (op === "H") {
      const next = read();
      x = relative ? x + next : next;
      points.push([x, y]);
      continue;
    }
    if (op === "V") {
      const next = read();
      y = relative ? y + next : next;
      points.push([x, y]);
      continue;
    }
    if (op === "M" || op === "L" || op === "T") {
      const dx = read();
      const dy = read();
      x = relative ? x + dx : dx;
      y = relative ? y + dy : dy;
      if (op === "M") {
        startX = x;
        startY = y;
      }
      points.push([x, y]);
      if (op === "M") command = relative ? "l" : "L";
      continue;
    }
    if (op === "A") {
      read();
      read();
      read();
      read();
      read();
      const dx = read();
      const dy = read();
      x = relative ? x + dx : dx;
      y = relative ? y + dy : dy;
      points.push([x, y]);
      continue;
    }
    const pairs = op === "C" ? 3 : op === "S" || op === "Q" ? 2 : 0;
    if (pairs === 0) throw new Error(`unsupported path command ${command}`);
    for (let pair = 0; pair < pairs; pair += 1) {
      const dx = read();
      const dy = read();
      x = relative ? x + dx : dx;
      y = relative ? y + dy : dy;
      points.push([x, y]);
    }
  }
  return points;
}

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

  it("follows relative commands and commas", () => {
    expect(pathPoints("M1,2 L3,4")).toEqual([
      [1, 2],
      [3, 4],
    ]);
    expect(pathPoints("m1 1 l2 3")).toEqual([
      [1, 1],
      [3, 4],
    ]);
    expect(pathPoints("M0 0 h2 v-1")).toEqual([
      [0, 0],
      [2, 0],
      [2, -1],
    ]);
  });

  it("keeps the settings gear inside a centered 16 box", () => {
    const entry = source.slice(source.indexOf("settings:"));
    const start = entry.indexOf('"');
    const end = entry.indexOf('"', start + 1);
    const d = entry.slice(start + 1, end);
    const nums = pathPoints(d);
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
