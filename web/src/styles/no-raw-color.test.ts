import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";

const srcRoot = join(import.meta.dirname, "..");
const literal = /#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(/;

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return walk(path);
    return path;
  });
}

function sourceFiles() {
  return walk(srcRoot).filter(
    (path) => /\.(tsx|ts|css)$/.test(path) && !/\.test\.(tsx|ts)$/.test(path),
  );
}

describe("raw colors", () => {
  it("keeps color literals inside the token blocks", () => {
    const offenders: string[] = [];
    for (const path of sourceFiles()) {
      let text = readFileSync(path, "utf8");
      if (path.endsWith(`${join("styles", "index.css")}`)) {
        text = text
          .replace(/:root\s*\{[^}]*\}/, "")
          .replace(/\[data-theme="light"\]\s*\{[^}]*\}/, "");
      }
      if (path.endsWith(`${join("lib", "search-locate.ts")}`)) {
        // Highlight fallback for iframes that do not have the token variable.
        text = text.replaceAll("var(--mino-accent, #4493f8)", "var(--mino-accent)");
        text = text.replaceAll("var(--mino-bg-canvas, #0d1117)", "var(--mino-bg-canvas)");
        text = text.replaceAll("var(--mino-bg-overlay, #151b23)", "var(--mino-bg-overlay)");
        text = text.replaceAll("var(--mino-border, #3d444d)", "var(--mino-border)");
        text = text.replaceAll("var(--mino-fg, #e6edf3)", "var(--mino-fg)");
        text = text.replaceAll("var(--mino-fg-muted, #9198a1)", "var(--mino-fg-muted)");
        text = text.replaceAll(
          "var(--mino-shadow-overlay, 0 8px 24px rgb(1 4 9 / 40%))",
          "var(--mino-shadow-overlay)",
        );
      }
      if (literal.test(text)) offenders.push(relative(srcRoot, path));
    }
    expect(offenders).toEqual([]);
  });

  it("does not set data-theme", () => {
    const setters = sourceFiles().filter((path) => {
      if (path.endsWith(`${join("styles", "index.css")}`)) return false;
      return /data-theme\s*=/.test(readFileSync(path, "utf8"));
    });
    expect(setters).toEqual([]);
  });
});
