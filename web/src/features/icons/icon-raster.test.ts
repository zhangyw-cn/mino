import { describe, expect, it, vi } from "vitest";
import type { IconState } from "../../lib/api";
import { ensureIconRasters, ICON_RASTER_JOBS } from "./icon-raster";

const iconState: IconState = {
  version: "0123456789abcdef",
  mode: "auto",
  color: "indigo",
  mark: { kind: "text", value: "DE" },
  rasters: [],
  manifestHref: "/manifest.webmanifest?v=0123456789abcdef",
};

describe("ICON_RASTER_JOBS", () => {
  it("lists the six fixed raster files and sizes", () => {
    expect(ICON_RASTER_JOBS).toEqual([
      { file: "tab-32.png", variant: "tab", size: 32 },
      { file: "app-180.png", variant: "app", size: 180 },
      { file: "app-192.png", variant: "app", size: 192 },
      { file: "app-512.png", variant: "app", size: 512 },
      { file: "maskable-192.png", variant: "maskable", size: 192 },
      { file: "maskable-512.png", variant: "maskable", size: 512 },
    ]);
  });
});

describe("ensureIconRasters", () => {
  it("fetches only missing raster variants, renders the right sizes, and uploads", async () => {
    const calls: string[] = [];
    const fetchImpl = async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push(`${init?.method ?? "GET"} ${String(input)}`);
      if (String(input).endsWith(".svg")) return new Response("<svg/>");
      if (init?.method === "PUT") return new Response(null, { status: 204 });
      return new Response("no", { status: 404 });
    };
    const sizes: number[] = [];
    await expect(
      ensureIconRasters(
        { ...iconState, rasters: ["tab-32.png", "app-192.png"] },
        {
          fetchImpl,
          render: async (_, size) => {
            sizes.push(size);
            return new Blob(["png"]);
          },
        },
      ),
    ).resolves.toBe(true);
    expect(sizes.sort((a, b) => a - b)).toEqual([180, 192, 512, 512]);
    expect(calls.some((call) => call === "PUT /api/icon/0123456789abcdef/app-180.png")).toBe(
      true,
    );
    expect(
      calls.some((call) => call.startsWith("PUT /api/icon/0123456789abcdef/maskable-192.png")),
    ).toBe(true);
  });

  it("returns false when an upload is rejected", async () => {
    const fetchImpl = async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith(".svg")) return new Response("<svg/>");
      if (init?.method === "PUT") return new Response("conflict", { status: 409 });
      return new Response("no", { status: 404 });
    };
    await expect(
      ensureIconRasters(iconState, { fetchImpl, render: async () => new Blob(["png"]) }),
    ).resolves.toBe(false);
  });

  it("does nothing when every raster already exists", async () => {
    const fetchImpl = vi.fn(async () => new Response("unused"));
    const render = vi.fn(async () => new Blob(["png"]));
    await expect(
      ensureIconRasters(
        { ...iconState, rasters: ICON_RASTER_JOBS.map((job) => job.file) },
        { fetchImpl, render },
      ),
    ).resolves.toBe(true);
    expect(fetchImpl).not.toHaveBeenCalled();
    expect(render).not.toHaveBeenCalled();
  });

  it("fetches each SVG variant once and reuses its text for every size", async () => {
    const gets: string[] = [];
    const rendered: { svg: string; size: number }[] = [];
    const fetchImpl = async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (init?.method === "PUT") return new Response(null, { status: 204 });
      if (url.endsWith(".svg")) {
        gets.push(url);
        return new Response(`<svg data-url="${url}"/>`);
      }
      return new Response("no", { status: 404 });
    };
    await expect(
      ensureIconRasters(iconState, {
        fetchImpl,
        render: async (svg, size) => {
          rendered.push({ svg, size });
          return new Blob(["png"]);
        },
      }),
    ).resolves.toBe(true);
    expect(gets.sort()).toEqual([
      "/icons/0123456789abcdef/app.svg",
      "/icons/0123456789abcdef/maskable.svg",
      "/icons/0123456789abcdef/tab.svg",
    ]);
    expect(rendered).toHaveLength(6);
    expect(new Set(rendered.map((entry) => entry.svg)).size).toBe(3);
    expect(rendered.filter((entry) => entry.svg.includes("/app.svg"))).toHaveLength(3);
    expect(rendered.filter((entry) => entry.svg.includes("/maskable.svg"))).toHaveLength(2);
    expect(rendered.filter((entry) => entry.svg.includes("/tab.svg"))).toHaveLength(1);
  });

  it("returns false when fetching an SVG fails", async () => {
    const fetchImpl = async () => new Response("no", { status: 500 });
    await expect(
      ensureIconRasters(iconState, { fetchImpl, render: async () => new Blob(["png"]) }),
    ).resolves.toBe(false);
  });

  it("returns false when a request throws", async () => {
    const fetchImpl = async () => {
      throw new TypeError("network down");
    };
    await expect(
      ensureIconRasters(iconState, { fetchImpl, render: async () => new Blob(["png"]) }),
    ).resolves.toBe(false);
  });

  it("returns false when rendering fails", async () => {
    const fetchImpl = async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith(".svg")) return new Response("<svg/>");
      if (init?.method === "PUT") return new Response(null, { status: 204 });
      return new Response("no", { status: 404 });
    };
    await expect(
      ensureIconRasters(iconState, {
        fetchImpl,
        render: async () => {
          throw new Error("canvas export failed");
        },
      }),
    ).resolves.toBe(false);
  });

  it("passes the abort signal to every request", async () => {
    const controller = new AbortController();
    const signals: (AbortSignal | null | undefined)[] = [];
    const fetchImpl = async (input: RequestInfo | URL, init?: RequestInit) => {
      signals.push(init?.signal);
      if (String(input).endsWith(".svg")) return new Response("<svg/>");
      if (init?.method === "PUT") return new Response(null, { status: 204 });
      return new Response("no", { status: 404 });
    };
    await expect(
      ensureIconRasters(
        { ...iconState, rasters: ["tab-32.png"] },
        {
          fetchImpl,
          render: async () => new Blob(["png"]),
          signal: controller.signal,
        },
      ),
    ).resolves.toBe(true);
    expect(signals.length).toBeGreaterThan(0);
    expect(signals.every((signal) => signal === controller.signal)).toBe(true);
  });

  it("makes no requests when the signal is already aborted", async () => {
    const controller = new AbortController();
    controller.abort();
    const fetchImpl = vi.fn(async () => new Response("unused"));
    await expect(
      ensureIconRasters(iconState, {
        fetchImpl,
        render: async () => new Blob(["png"]),
        signal: controller.signal,
      }),
    ).resolves.toBe(false);
    expect(fetchImpl).not.toHaveBeenCalled();
  });
});
