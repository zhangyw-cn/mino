export type HTTPResult = {
  status: number;
  headers: Record<string, string>;
  body: string;
};

type HTTPOptions = {
  signal?: AbortSignal;
};

export async function http(
  request: unknown,
  options?: HTTPOptions,
  fetchImpl?: typeof fetch,
): Promise<HTTPResult> {
  const signal = readSignal(options);
  if (signal?.aborted) {
    throw new Error("已取消");
  }

  const controller = new AbortController();
  const abortFromCaller = () => controller.abort();
  signal?.addEventListener("abort", abortFromCaller);

  try {
    const doFetch = fetchImpl ?? fetch;
    const response = await doFetch("/api/dev/http/fetch", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
      signal: controller.signal,
    });
    if (response.status !== 200) throw await jsonError(response);
    return await readResult(response);
  } catch (err) {
    if (signal?.aborted) throw new Error("已取消");
    throw err;
  } finally {
    signal?.removeEventListener("abort", abortFromCaller);
  }
}

function readSignal(options: HTTPOptions | undefined): AbortSignal | undefined {
  if (options === undefined) return undefined;
  if (options === null || typeof options !== "object" || Array.isArray(options)) {
    throw new Error("请求无效");
  }
  if (options.signal === undefined) return undefined;
  if (!(options.signal instanceof AbortSignal)) throw new Error("请求无效");
  return options.signal;
}

async function readResult(response: Response): Promise<HTTPResult> {
  let payload: unknown;
  try {
    payload = await response.json();
  } catch {
    throw new Error("请求失败");
  }
  if (!isRecord(payload) || typeof payload.status !== "number" || typeof payload.body !== "string") {
    throw new Error("请求失败");
  }
  if (!isStringRecord(payload.headers)) throw new Error("请求失败");
  return { status: payload.status, headers: payload.headers, body: payload.body };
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

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function isStringRecord(value: unknown): value is Record<string, string> {
  if (!isRecord(value)) return false;
  return Object.values(value).every((item) => typeof item === "string");
}