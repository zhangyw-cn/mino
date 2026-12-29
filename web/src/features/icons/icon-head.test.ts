import { afterEach, describe, expect, it } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { IconState } from "../../lib/api";
import { setIconHead } from "./icon-head";

const iconState: IconState = {
  version: "0123456789abcdef",
  mode: "auto",
  color: "indigo",
  mark: { kind: "text", value: "DE" },
  rasters: [],
  manifestHref: "/manifest.webmanifest?v=0123456789abcdef",
};

afterEach(() => {
  document.head
    .querySelectorAll('link[data-mino-icon], link[rel="stylesheet"]')
    .forEach((node) => node.remove());
});

describe("setIconHead", () => {
  it("replaces only its own icon links and adds PNGs that exist", () => {
    document.head.insertAdjacentHTML("beforeend", '<link rel="stylesheet" href="/app.css">');
    setIconHead({ ...iconState, rasters: ["tab-32.png", "app-180.png"] });
    expect(document.head.querySelector('link[rel="stylesheet"]')).not.toBeNull();
    expect(document.head.querySelectorAll("link[data-mino-icon]")).toHaveLength(4);
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      "/icons/0123456789abcdef/tab.svg",
    );
    expect(
      document.head.querySelector('link[rel="icon"][type="image/png"][sizes="32x32"]'),
    ).toHaveAttribute("href", "/icons/0123456789abcdef/tab-32.png");
    expect(
      document.head.querySelector('link[rel="apple-touch-icon"][sizes="180x180"]'),
    ).toHaveAttribute("href", "/icons/0123456789abcdef/app-180.png");
    expect(document.head.querySelector('link[rel="manifest"]')).toHaveAttribute(
      "href",
      iconState.manifestHref,
    );
    setIconHead({ ...iconState, version: "fedcba9876543210", rasters: [] });
    expect(document.head.querySelectorAll("link[data-mino-icon]")).toHaveLength(2);
    expect(
      document.head.querySelector('link[href="/icons/0123456789abcdef/tab.svg"]'),
    ).toBeNull();
    expect(
      document.head.querySelector('link[rel="icon"][type="image/svg+xml"]'),
    ).toHaveAttribute("href", "/icons/fedcba9876543210/tab.svg");
  });

  it("adds each raster link only when its file is present in rasters", () => {
    setIconHead({ ...iconState, rasters: ["app-180.png"] });
    expect(document.head.querySelector('link[rel="icon"][type="image/png"]')).toBeNull();
    expect(
      document.head.querySelector('link[rel="apple-touch-icon"][sizes="180x180"]'),
    ).toHaveAttribute("href", "/icons/0123456789abcdef/app-180.png");
    expect(document.head.querySelectorAll("link[data-mino-icon]")).toHaveLength(3);
  });

  it("is idempotent", () => {
    setIconHead({ ...iconState, rasters: ["tab-32.png", "app-180.png"] });
    setIconHead({ ...iconState, rasters: ["tab-32.png", "app-180.png"] });
    expect(document.head.querySelectorAll("link[data-mino-icon]")).toHaveLength(4);
  });
});
