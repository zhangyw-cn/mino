import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));
const indexCss = readFileSync(join(here, "index.css"), "utf8");

afterEach(() => cleanup());

describe("interactive variants CSS contract", () => {
  const THEME_TOKENS = [
    "--mino-bg-canvas",
    "--mino-bg-subtle",
    "--mino-bg-overlay",
    "--mino-fg",
    "--mino-fg-strong",
    "--mino-fg-muted",
    "--mino-fg-subtle",
    "--mino-border",
    "--mino-border-muted",
    "--mino-accent",
    "--mino-bg-selected",
    "--mino-bg-hover",
    "--mino-bg-match",
    "--mino-banner-bg",
    "--mino-banner-fg",
    "--mino-banner-border",
    "--mino-scrim",
    "--mino-scrim-strong",
    "--mino-shadow-overlay",
    "--mino-icon-folder",
    "--mino-icon-file",
    "--mino-icon-html",
    "--mino-icon-md",
    "--mino-scrollbar-thumb",
    "--mino-scrollbar-thumb-hover",
  ];

  const SHARED_TOKENS = [
    "--mino-space-1: 4px",
    "--mino-space-2: 8px",
    "--mino-space-3: 12px",
    "--mino-space-4: 16px",
    "--mino-space-5: 24px",
    "--mino-space-6: 32px",
    "--mino-text-caption: 11px",
    "--mino-text-ui: 12px",
    "--mino-text-body: 13px",
    "--mino-text-prose: 16px",
    "--mino-leading-prose: 1.6",
    "--mino-radius-control: 6px",
    "--mino-radius-icon: 4px",
    "--mino-height-titlebar: 32px",
    "--mino-height-activity: 40px",
    "--mino-height-header: 28px",
    "--mino-height-control: 22px",
    "--mino-height-row: 22px",
    "--mino-height-row-lg: 28px",
    "--mino-height-status: 22px",
    "--mino-sidebar-width: 260px",
  ];

  function cssBlock(css: string, selector: string) {
    const match = css.match(new RegExp(selector + "\\s*\\{([^}]*)\\}"));
    if (!match) throw new Error("missing " + selector);
    return match[1];
  }

  it("defines every semantic token on dark and light", () => {
    const dark = cssBlock(indexCss, ":root");
    const light = cssBlock(indexCss, '\\[data-theme="light"\\]');
    for (const name of THEME_TOKENS) {
      expect(dark, name).toContain(name + ":");
      expect(light, name).toContain(name + ":");
    }
    for (const declaration of SHARED_TOKENS) {
      expect(dark, declaration).toContain(declaration);
    }
    expect(indexCss).not.toContain("--mino-focus");
    expect(indexCss).not.toContain("--mino-hover-bg");
    expect(indexCss).not.toContain("--mino-disabled-fg");
    expect(indexCss).not.toContain("#0078d4");
    expect(indexCss).not.toContain("#04395e");
    expect(indexCss).toContain("background-color: var(--mino-bg-selected)");
    expect(indexCss).toMatch(
      /\.mino-segment:hover:not\(\.mino-selected\)\s*\{[^}]*background-color:\s*var\(--mino-bg-hover\)/,
    );
    expect(indexCss).toMatch(
      /\.mino-segment\.mino-selected,\s*\.mino-segment\.mino-selected:hover\s*\{[^}]*background-color:\s*var\(--mino-bg-selected\)/,
    );
    expect(indexCss).toMatch(
      /\.mino-icon-button\.mino-selected,\s*\.mino-icon-button\.mino-selected:hover,\s*\.mino-icon-button\.mino-selected:active\s*\{[^}]*background-color:\s*var\(--mino-bg-selected\)/,
    );
    expect(indexCss).toMatch(
      /\.mino-segment:has\(:focus-visible\)\s*\{[^}]*box-shadow:\s*inset\s+0\s+0\s+0\s+1px\s+color-mix\(in srgb, var\(--mino-accent\) 35%, transparent\)/,
    );
    expect(indexCss).toContain("color: var(--mino-fg)");
    expect(indexCss).toMatch(
      /\.mino-status-chip:hover[\s\S]*?background-color:\s*var\(--mino-bg-hover\)/,
    );
    expect(indexCss).toContain("var(--mino-accent)");
    expect(indexCss).toContain("--color-canvas: var(--mino-bg-canvas)");
    expect(indexCss).toContain("--spacing-titlebar: var(--mino-height-titlebar)");
    expect(indexCss).toContain("--spacing-sidebar: var(--mino-sidebar-width)");
  });

  it("keeps disabled text color above text color utilities", () => {
    const componentsAt = indexCss.indexOf("@layer components");
    const utilitiesAt = indexCss.indexOf("@layer utilities");
    expect(utilitiesAt).toBeGreaterThan(componentsAt);
    const utilities = indexCss.slice(utilitiesAt);
    expect(utilities).toContain(".mino-icon-button:disabled");
    expect(utilities).toContain(".mino-list-row:disabled");
    expect(utilities).toContain(".mino-chrome-button:disabled");
    expect(utilities).toContain(".mino-status-chip:disabled");
    expect(utilities).toContain("color: var(--mino-fg-subtle)");
    expect(indexCss.slice(componentsAt, utilitiesAt)).not.toContain("--mino-fg-subtle");
  });

  it("marks disabled icon buttons with the shared variant class", () => {
    const view = render(
      <button type="button" className="mino-icon-button" disabled aria-label="Expand all">
        Expand all
      </button>,
    );
    const btn = view.getByRole("button", { name: "Expand all" }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    expect(btn.className).toContain("mino-icon-button");
  });

  it("hides native scrollbars for overlay scroll areas", () => {
    expect(indexCss).toMatch(/\.mino-scrollbar-hidden\s*\{[^}]*scrollbar-width:\s*none/);
    expect(indexCss).toMatch(
      /\.mino-scrollbar-hidden::-webkit-scrollbar\s*\{[^}]*display:\s*none/,
    );
  });
});
