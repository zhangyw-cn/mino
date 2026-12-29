import { act, cleanup, render, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import type { IconCatalog, IconState } from "../../lib/api";
import { ensureIconRasters } from "./icon-raster";
import { useWorkspaceIcon } from "./useWorkspaceIcon";

vi.mock("./icon-raster", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./icon-raster")>();
  return { ...actual, ensureIconRasters: vi.fn() };
});

const ensureMock = vi.mocked(ensureIconRasters);

const RASTERS = [
  "tab-32.png",
  "app-180.png",
  "app-192.png",
  "app-512.png",
  "maskable-192.png",
  "maskable-512.png",
];

const iconState: IconState = {
  version: "0123456789abcdef",
  mode: "auto",
  color: "indigo",
  mark: { kind: "text", value: "DE" },
  rasters: RASTERS,
  manifestHref: "/manifest.webmanifest?v=0123456789abcdef",
};

const nextIconState: IconState = {
  ...iconState,
  version: "fedcba9876543210",
  manifestHref: "/manifest.webmanifest?v=fedcba9876543210",
};

const catalog: IconCatalog = {
  colors: [{ id: "indigo", label: "靛蓝", value: "#3730A3" }],
  glyphs: [{ id: "terminal-window", label: "终端窗口", path: "M0 0" }],
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

type Responder = (init?: RequestInit) => Response | Promise<Response>;

function stubFetch(options: {
  state: Responder | Responder[];
  catalog?: Responder | Responder[];
}) {
  const stateQueue = Array.isArray(options.state) ? [...options.state] : [options.state];
  const catalogQueue = options.catalog
    ? Array.isArray(options.catalog)
      ? [...options.catalog]
      : [options.catalog]
    : [() => json(catalog)];
  const calls: string[] = [];
  const next = (queue: Responder[], fallback: Responder): Responder => {
    if (queue.length === 0) return fallback;
    return queue.length > 1 ? (queue.shift() as Responder) : queue[0];
  };
  const notFound: Responder = () => new Response("no", { status: 404 });
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    calls.push(url);
    if (url.includes("/api/icon/options")) {
      return Promise.resolve(next(catalogQueue, notFound)(init));
    }
    if (url.endsWith("/api/icon")) {
      return Promise.resolve(next(stateQueue, notFound)(init));
    }
    return Promise.resolve(notFound(init));
  });
  return {
    calls,
    stateCalls: () => calls.filter((url) => url.endsWith("/api/icon")).length,
    catalogCalls: () => calls.filter((url) => url.includes("/api/icon/options")).length,
  };
}

const iconHref = (version: string) => `/icons/${version}/tab.svg`;

beforeEach(() => {
  ensureMock.mockReset();
  document.head.querySelectorAll("link[data-mino-icon]").forEach((node) => node.remove());
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  document.head.querySelectorAll("link[data-mino-icon]").forEach((node) => node.remove());
});

describe("useWorkspaceIcon", () => {
  it("loads state and catalog, then writes the head links", async () => {
    stubFetch({ state: () => json(iconState) });
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(result.current.data.current?.version).toBe(iconState.version));
    expect(result.current.data.catalog?.colors).toHaveLength(1);
    expect(result.current.data.error).toBeNull();
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(iconState.version),
    );
    expect(ensureMock).not.toHaveBeenCalled();
  });

  it("refresh updates links and a later fetch failure sets error", async () => {
    const api = stubFetch({
      state: [
        () => json(iconState),
        () => json(nextIconState),
        () => new Response("no", { status: 500 }),
      ],
    });
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(result.current.data.current?.version).toBe(iconState.version));

    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.data.current?.version).toBe(nextIconState.version);
    expect(result.current.data.error).toBeNull();
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(nextIconState.version),
    );
    expect(document.head.querySelector('link[rel="manifest"]')).toHaveAttribute(
      "href",
      nextIconState.manifestHref,
    );

    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.data.error).not.toBeNull();
    expect(result.current.data.current?.version).toBe(nextIconState.version);
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(nextIconState.version),
    );
    expect(api.stateCalls()).toBe(3);
    expect(api.catalogCalls()).toBe(1);
  });

  it("sets error and keeps current null when the initial load fails", async () => {
    stubFetch({ state: () => new Response("no", { status: 500 }) });
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(result.current.data.error).not.toBeNull());
    expect(result.current.data.current).toBeNull();
    expect(result.current.data.catalog).toBeNull();
    expect(document.head.querySelector("link[data-mino-icon]")).toBeNull();
  });

  it("retries the initial load through onRetry", async () => {
    const api = stubFetch({
      state: [() => new Response("no", { status: 500 }), () => json(iconState)],
      catalog: [() => new Response("no", { status: 500 }), () => json(catalog)],
    });
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(result.current.data.error).not.toBeNull());

    act(() => {
      result.current.data.onRetry();
    });
    await waitFor(() => expect(result.current.data.current?.version).toBe(iconState.version));
    expect(result.current.data.error).toBeNull();
    expect(result.current.data.catalog?.colors).toHaveLength(1);
    expect(api.stateCalls()).toBe(2);
    expect(api.catalogCalls()).toBe(2);
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(iconState.version),
    );
  });

  it("prepares missing rasters and applies the refreshed state", async () => {
    const first = { ...iconState, rasters: [] };
    const second = { ...iconState, rasters: RASTERS };
    const api = stubFetch({ state: [() => json(first), () => json(second)] });
    ensureMock.mockResolvedValue(true);
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(result.current.data.current?.version).toBe(iconState.version));
    await waitFor(() => expect(ensureMock).toHaveBeenCalledTimes(1));
    expect(ensureMock.mock.calls[0]?.[0]).toEqual(first);
    expect(ensureMock.mock.calls[0]?.[1]?.signal).toBeInstanceOf(AbortSignal);

    await waitFor(() => expect(api.stateCalls()).toBe(2));
    await waitFor(() => expect(result.current.data.current?.rasters).toEqual(RASTERS));
    expect(document.head.querySelector('link[rel="icon"][type="image/png"][sizes="32x32"]')).toHaveAttribute(
      "href",
      `/icons/${iconState.version}/tab-32.png`,
    );
    expect(
      document.head.querySelector('link[rel="apple-touch-icon"][sizes="180x180"]'),
    ).toHaveAttribute("href", `/icons/${iconState.version}/app-180.png`);
    expect(document.head.querySelector('link[rel="manifest"]')).toHaveAttribute(
      "href",
      second.manifestHref,
    );
    expect(result.current.data.error).toBeNull();
    expect(ensureMock).toHaveBeenCalledTimes(1);
  });

  it("swallows raster failures, keeps rendering, and stops when the reread is identical", async () => {
    const api = stubFetch({ state: () => json({ ...iconState, rasters: [] }) });
    ensureMock.mockRejectedValue(new Error("raster boom"));
    function Probe() {
      const { data } = useWorkspaceIcon();
      return <p>{data.error ?? data.current?.version ?? "loading"}</p>;
    }
    const view = render(<Probe />);
    expect(await view.findByText(iconState.version)).toBeTruthy();
    await waitFor(() => expect(ensureMock).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(api.stateCalls()).toBe(2));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(view.queryByText("raster boom")).toBeNull();
    expect(api.stateCalls()).toBe(2);
    expect(ensureMock).toHaveBeenCalledTimes(1);
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(iconState.version),
    );
  });

  it("rereads the current icon after a raster failure and retries the new version", async () => {
    const first = { ...iconState, rasters: [] };
    const second = { ...nextIconState, rasters: [] };
    const retried = { ...nextIconState, rasters: RASTERS };
    const api = stubFetch({
      state: [() => json(first), () => json(second), () => json(retried)],
    });
    ensureMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    const { result } = renderHook(() => useWorkspaceIcon());

    await waitFor(() => expect(ensureMock).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(result.current.data.current?.version).toBe(nextIconState.version));
    await waitFor(() => expect(ensureMock).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(result.current.data.current?.rasters).toEqual(RASTERS));

    expect(ensureMock.mock.calls[0]?.[0]).toEqual(first);
    expect(ensureMock.mock.calls[1]?.[0]).toEqual(second);
    expect(ensureMock.mock.calls[1]?.[1]?.signal).toBeInstanceOf(AbortSignal);
    expect(api.stateCalls()).toBe(3);
    expect(result.current.data.error).toBeNull();
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(nextIconState.version),
    );
    expect(
      document.head.querySelector('link[rel="icon"][type="image/png"][sizes="32x32"]'),
    ).toHaveAttribute("href", `/icons/${nextIconState.version}/tab-32.png`);
    expect(document.head.querySelector('link[rel="manifest"]')).toHaveAttribute(
      "href",
      nextIconState.manifestHref,
    );
  });

  it("aborts in-flight icon requests on unmount", async () => {
    const signals: AbortSignal[] = [];
    vi.stubGlobal("fetch", (_input: RequestInfo | URL, init?: RequestInit) => {
      if (init?.signal) signals.push(init.signal);
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => reject(new Error("aborted")), { once: true });
      });
    });
    const { unmount } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(signals.length).toBe(2));
    unmount();
    expect(signals.every((signal) => signal.aborted)).toBe(true);
  });

  it("ignores a superseded state response after refresh", async () => {
    let resolveInitialState!: (response: Response) => void;
    const initialStateResponse = new Promise<Response>((resolve) => {
      resolveInitialState = resolve;
    });
    let stateCalls = 0;
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes("/api/icon/options")) return Promise.resolve(json(catalog));
      if (url.endsWith("/api/icon")) {
        stateCalls += 1;
        if (stateCalls === 1) return initialStateResponse;
        return Promise.resolve(json(nextIconState));
      }
      return Promise.resolve(new Response("no", { status: 404 }));
    });
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(stateCalls).toBe(1));
    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.data.current?.version).toBe(nextIconState.version);

    await act(async () => {
      resolveInitialState(json(iconState));
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(result.current.data.current?.version).toBe(nextIconState.version);
    expect(result.current.data.error).toBeNull();
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(nextIconState.version),
    );
  });

  it("ignores raster completion after refresh replaces the current icon", async () => {
    let resolveRaster!: (value: boolean) => void;
    let rasterSignal: AbortSignal | undefined;
    ensureMock.mockImplementation((_icon, options) => {
      rasterSignal = options?.signal;
      return new Promise<boolean>((resolve) => {
        resolveRaster = resolve;
      });
    });
    const api = stubFetch({
      state: [() => json({ ...iconState, rasters: [] }), () => json(nextIconState)],
    });
    const { result } = renderHook(() => useWorkspaceIcon());
    await waitFor(() => expect(ensureMock).toHaveBeenCalledTimes(1));

    await act(async () => {
      await result.current.refresh();
    });
    expect(result.current.data.current?.version).toBe(nextIconState.version);
    expect(rasterSignal?.aborted).toBe(true);

    await act(async () => {
      resolveRaster(true);
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(api.stateCalls()).toBe(2);
    expect(result.current.data.current?.version).toBe(nextIconState.version);
    expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]')).toHaveAttribute(
      "href",
      iconHref(nextIconState.version),
    );
  });
});
