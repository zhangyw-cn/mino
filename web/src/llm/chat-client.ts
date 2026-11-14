export type ChatMessage = {
  role: "system" | "user" | "assistant";
  content: string;
};

type ChatOptions = {
  signal?: AbortSignal;
};

type ParsedEvent =
  | { kind: "delta"; text: string }
  | { kind: "error"; error: string }
  | { kind: "done" }
  | { kind: "skip" };

export async function chat(
  messages: ChatMessage[],
  onText?: (text: string) => void,
  options?: ChatOptions,
  fetchImpl?: typeof fetch,
): Promise<string> {
  if (onText !== undefined && typeof onText !== "function") {
    throw new Error("onText 必须是函数");
  }

  const signal = readSignal(options);
  if (signal?.aborted) {
    throw new Error("已取消");
  }

  const controller = new AbortController();
  const abortFromCaller = () => controller.abort();
  signal?.addEventListener("abort", abortFromCaller);

  try {
    const doFetch = fetchImpl ?? fetch;
    const response = await doFetch("/api/dev/llm/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ messages }),
      signal: controller.signal,
    });
    return await readReply(response, onText, controller);
  } catch (err) {
    if (signal?.aborted) throw new Error("已取消");
    throw err;
  } finally {
    signal?.removeEventListener("abort", abortFromCaller);
  }
}

function readSignal(options: ChatOptions | undefined): AbortSignal | undefined {
  if (options === undefined) return undefined;
  if (options === null || typeof options !== "object" || Array.isArray(options)) {
    throw new Error("请求无效");
  }
  if (options.signal === undefined) return undefined;
  if (!(options.signal instanceof AbortSignal)) throw new Error("请求无效");
  return options.signal;
}

async function readReply(
  response: Response,
  onText: ((text: string) => void) | undefined,
  controller: AbortController,
): Promise<string> {
  const contentType = response.headers.get("content-type") ?? "";
  if (contentType.includes("application/json")) throw await jsonError(response);
  if (!response.body) throw new Error("请求失败");

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let full = "";

  const take = (block: string): "done" | "continue" => {
    if (block.trim() === "") return "continue";
    const parsed = parseBlock(block);
    if (parsed.kind === "skip") return "continue";
    if (parsed.kind === "error") throw new Error(parsed.error);
    if (parsed.kind === "done") return "done";
    full += parsed.text;
    if (onText) {
      try {
        onText(parsed.text);
      } catch (err) {
        controller.abort();
        throw err;
      }
    }
    return "continue";
  };

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const parts = buffer.split("\n\n");
    buffer = parts.pop() ?? "";
    for (const part of parts) {
      if (take(part) === "done") return full;
    }
  }

  buffer += decoder.decode();
  if (buffer.trim() !== "" && take(buffer) === "done") return full;
  throw new Error("请求失败");
}

async function jsonError(response: Response): Promise<Error> {
  try {
    const payload: unknown = await response.json();
    if (isRecord(payload) && typeof payload.error === "string") return new Error(payload.error);
  } catch {
    return new Error("请求失败");
  }
  return new Error("请求失败");
}

function parseBlock(block: string): ParsedEvent {
  let event = "";
  const dataLines: string[] = [];
  for (const rawLine of block.split("\n")) {
    const line = rawLine.endsWith("\r") ? rawLine.slice(0, -1) : rawLine;
    if (line === "" || line.startsWith(":")) continue;
    if (line.startsWith("event:")) {
      event = line.slice("event:".length).trim();
      continue;
    }
    if (line.startsWith("data:")) {
      const value = line.slice("data:".length);
      dataLines.push(value.startsWith(" ") ? value.slice(1) : value);
    }
  }

  if (event === "done") return { kind: "done" };
  if (event !== "delta" && event !== "error") return { kind: "skip" };

  let payload: unknown;
  try {
    payload = JSON.parse(dataLines.join("\n"));
  } catch {
    throw new Error("请求失败");
  }

  if (event === "delta") {
    if (!isRecord(payload) || typeof payload.text !== "string") throw new Error("请求失败");
    return { kind: "delta", text: payload.text };
  }
  if (!isRecord(payload) || typeof payload.error !== "string") throw new Error("请求失败");
  return { kind: "error", error: payload.error };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object";
}
