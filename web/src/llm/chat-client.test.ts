import { describe, expect, it, vi } from "vitest";
import { chat, type ChatMessage } from "./chat-client";
import { installChat } from "./chat-global";

const messages: ChatMessage[] = [{ role: "user", content: "hi" }];

type RecordedRequest = {
  url: string;
  method: string;
  body: string;
  contentType: string | null;
};

function recordedFetch(response: Response | (() => Promise<Response>)) {
  const calls: RecordedRequest[] = [];
  const fetchImpl: typeof fetch = async (input, init) => {
    const headers = new Headers(init?.headers);
    calls.push({
      url: String(input),
      method: init?.method ?? "GET",
      body: typeof init?.body === "string" ? init.body : "",
      contentType: headers.get("content-type"),
    });
    return typeof response === "function" ? response() : response;
  };
  return { calls, fetchImpl };
}

function eventStream(parts: string[]): Response {
  const encoder = new TextEncoder();
  return new Response(
    new ReadableStream({
      start(controller) {
        for (const part of parts) controller.enqueue(encoder.encode(part));
        controller.close();
      },
    }),
    { status: 200, headers: { "Content-Type": "text/event-stream; charset=utf-8" } },
  );
}

describe("installChat", () => {
  it("keeps existing fields and sets chat", () => {
    const mino = { n: 1 };
    const target: { Mino: { n: number; chat?: typeof chat } } = { Mino: mino };
    installChat(target);
    expect(target.Mino).toBe(mino);
    expect(target.Mino.n).toBe(1);
    expect(target.Mino.chat).toBe(chat);
  });

  it("replaces a null Mino with an object that has chat", () => {
    const target: { Mino: { chat: typeof chat } | null } = { Mino: null };
    installChat(target);
    expect(target.Mino).toEqual({ chat });
  });
});

describe("chat", () => {
  it("posts messages without a model and concatenates delta text", async () => {
    const { calls, fetchImpl } = recordedFetch(
      eventStream([
        'event: delta\ndata: {"text":"a"}\n\n',
        'event: delta\ndata: {"text":"b"}\n\nevent: done\ndata: {}\n\n',
      ]),
    );
    const parts: string[] = [];
    const reply = await chat(messages, (text) => parts.push(text), undefined, fetchImpl);

    expect(parts).toEqual(["a", "b"]);
    expect(reply).toBe("ab");
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe("/api/dev/llm/chat");
    expect(calls[0]?.method).toBe("POST");
    expect(JSON.parse(calls[0]?.body ?? "")).toEqual({ messages });
    expect(JSON.parse(calls[0]?.body ?? "")).not.toHaveProperty("model");
  });

  it("rejects with the JSON error string", async () => {
    const { fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ error: "尚未填写 API 密钥" }), {
        status: 400,
        headers: { "Content-Type": "application/json; charset=utf-8" },
      }),
    );
    await expect(chat(messages, undefined, undefined, fetchImpl)).rejects.toThrow("尚未填写 API 密钥");
  });

  it("rejects with the error event string", async () => {
    const { fetchImpl } = recordedFetch(
      eventStream(['event: error\ndata: {"error":"上游请求失败"}\n\n']),
    );
    await expect(chat(messages, undefined, undefined, fetchImpl)).rejects.toThrow("上游请求失败");
  });

  it("rejects with 已取消 when the signal is already aborted and does not call fetch", async () => {
    const fetchImpl = vi.fn<typeof fetch>();
    const signal = AbortSignal.abort();
    await expect(chat(messages, undefined, { signal }, fetchImpl)).rejects.toThrow("已取消");
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("rejects when the second argument is not a function and does not call fetch", async () => {
    const fetchImpl = vi.fn<typeof fetch>();
    await expect(
      chat(messages, "no" as unknown as (text: string) => void, undefined, fetchImpl),
    ).rejects.toThrow("onText 必须是函数");
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("rejects with 请求失败 when a JSON body has no error string", async () => {
    const { fetchImpl } = recordedFetch(
      new Response(JSON.stringify({ nope: true }), {
        status: 500,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await expect(chat(messages, undefined, undefined, fetchImpl)).rejects.toThrow("请求失败");
  });

  it("aborts the fetch and rethrows when onText throws", async () => {
    let aborted = false;
    const fetchImpl: typeof fetch = async (_input, init) => {
      init?.signal?.addEventListener("abort", () => {
        aborted = true;
      });
      return eventStream(['event: delta\ndata: {"text":"a"}\n\nevent: done\ndata: {}\n\n']);
    };
    const boom = new Error("callback failed");
    await expect(
      chat(
        messages,
        () => {
          throw boom;
        },
        undefined,
        fetchImpl,
      ),
    ).rejects.toBe(boom);
    expect(aborted).toBe(true);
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
        const signal = init?.signal;
        if (!signal) {
          reject(new Error("missing signal"));
          return;
        }
        if (signal.aborted) {
          reject(new DOMException("The operation was aborted.", "AbortError"));
          return;
        }
        signal.addEventListener("abort", () => {
          reject(new DOMException("The operation was aborted.", "AbortError"));
        });
      });
    };
    const pending = chat(messages, undefined, { signal: controller.signal }, fetchImpl);
    await started;
    controller.abort();
    await expect(pending).rejects.toThrow("已取消");
  });
});
