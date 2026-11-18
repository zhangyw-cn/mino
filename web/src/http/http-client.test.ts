import { describe, expect, it, vi } from "vitest";
import { http } from "./http-client";
import { installHttp } from "./http-global";

const request = {
  method: "POST",
  url: "https://example.com/v1/items",
  headers: { "Content-Type": "application/json" },
  body: "{\"name\":\"a\"}",
};

function recordedFetch(response: Response) {
  const calls: { url: string; method: string; body: string }[] = [];
  const fetchImpl: typeof fetch = async (input, init) => {
    calls.push({
      url: String(input),
      method: init?.method ?? "GET",
      body: typeof init?.body === "string" ? init.body : "",
    });
    return response;
  };
  return { calls, fetchImpl };
}

describe("installHttp", () => {
  it("keeps existing fields and sets http", () => {
    const mino = { chat: () => undefined };
    const target: { Mino: { chat: () => undefined; http?: typeof http } } = { Mino: mino };
    installHttp(target);
    expect(target.Mino).toBe(mino);
    expect(target.Mino.chat).toBe(mino.chat);
    expect(target.Mino.http).toBe(http);
  });

  it("replaces a null Mino with an object that has http", () => {
    const target: { Mino: { http: typeof http } | null } = { Mino: null };
    installHttp(target);
    expect(target.Mino).toEqual({ http });
  });
});

describe("http", () => {
  it("posts the request object unchanged", async () => {
    const { calls, fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ status: 201, headers: { "Content-Type": "application/json" }, body: "{\"id\":1}", extra: true }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    const result = await http(request, undefined, fetchImpl);
    expect(result).toEqual({ status: 201, headers: { "Content-Type": "application/json" }, body: "{\"id\":1}" });
    expect(calls[0]).toEqual({
      url: "/api/dev/http/fetch",
      method: "POST",
      body: JSON.stringify(request),
    });
  });

  it("rejects with the JSON error string", async () => {
    const { fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ error: "地址无效" }), {
        status: 400,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(http(request, undefined, fetchImpl)).rejects.toThrow("地址无效");
  });

  it("rejects with 请求失败 when the success shape is wrong", async () => {
    const { fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ status: 200, headers: [], body: "" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(http(request, undefined, fetchImpl)).rejects.toThrow("请求失败");
  });

  it("rejects with 请求失败 when a non-200 body has no error string", async () => {
    const { fetchImpl } = recordedFetch(new Response("nope", { status: 502 }));
    await expect(http(request, undefined, fetchImpl)).rejects.toThrow("请求失败");
  });

  it("rejects with 已取消 and does not fetch when the signal is already aborted", async () => {
    const fetchImpl = vi.fn<typeof fetch>();
    await expect(http(request, { signal: AbortSignal.abort() }, fetchImpl)).rejects.toThrow("已取消");
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("rejects with 请求无效 and does not fetch when options is an array", async () => {
    const fetchImpl = vi.fn<typeof fetch>();
    await expect(http(request, [] as unknown as { signal?: AbortSignal }, fetchImpl)).rejects.toThrow("请求无效");
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("rejects with 已取消 when the signal aborts during fetch", async () => {
    const controller = new AbortController();
    let markStarted: () => void = () => {};
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    const fetchImpl: typeof fetch = (_input, init) => {
      markStarted();
      return new Promise((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => {
          reject(new DOMException("The operation was aborted.", "AbortError"));
        });
      });
    };
    const pending = http(request, { signal: controller.signal }, fetchImpl);
    await started;
    controller.abort();
    await expect(pending).rejects.toThrow("已取消");
  });
});