export type LineLoc = {
  line: number;
  text: string;
  ranges: [number, number][];
};

export type Snippet = {
  text: string;
  ranges: [number, number][];
  loc: LineLoc | null;
};

export type SearchFileResult = {
  path: string;
  matches: number;
  truncated: boolean;
  snippets: Snippet[];
};

export type FulltextResponse = {
  enabled: boolean;
  building: boolean;
  indexed: number;
  total: number;
  capped: boolean;
  results: SearchFileResult[];
};

export type Segment = { text: string; hit: boolean };

const EMPTY: FulltextResponse = {
  enabled: false,
  building: false,
  indexed: 0,
  total: 0,
  capped: false,
  results: [],
};

function count(value: unknown): number {
  return typeof value === "number" && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
}

function toRanges(value: unknown): [number, number][] {
  if (!Array.isArray(value)) return [];
  const out: [number, number][] = [];
  for (const item of value) {
    if (!Array.isArray(item) || item.length !== 2) continue;
    const [start, end] = item as [unknown, unknown];
    if (typeof start !== "number" || typeof end !== "number") continue;
    if (!Number.isInteger(start) || !Number.isInteger(end) || end <= start) continue;
    out.push([start, end]);
  }
  return out;
}

function toLineLoc(value: unknown): LineLoc | null {
  if (!value || typeof value !== "object") return null;
  const body = value as { line?: unknown; text?: unknown; ranges?: unknown };
  if (typeof body.line !== "number" || !Number.isInteger(body.line) || body.line < 0) return null;
  if (typeof body.text !== "string" || body.text === "") return null;
  const text = body.text;
  const ranges = toRanges(body.ranges).filter(([, end]) => end <= text.length);
  return { line: body.line, text, ranges };
}

function toSnippet(value: unknown): Snippet | null {
  if (!value || typeof value !== "object") return null;
  const body = value as { text?: unknown; ranges?: unknown; loc?: unknown };
  if (typeof body.text !== "string") return null;
  return { text: body.text, ranges: toRanges(body.ranges), loc: toLineLoc(body.loc) };
}

function toFile(value: unknown): SearchFileResult | null {
  if (!value || typeof value !== "object") return null;
  const body = value as Record<string, unknown>;
  if (typeof body.path !== "string" || body.path === "") return null;
  const snippets = Array.isArray(body.snippets)
    ? body.snippets.map(toSnippet).filter((item): item is Snippet => item !== null)
    : [];
  return {
    path: body.path,
    matches: count(body.matches),
    truncated: body.truncated === true,
    snippets,
  };
}

export function toFulltextResponse(body: unknown): FulltextResponse {
  if (!body || typeof body !== "object") return { ...EMPTY, results: [] };
  const raw = body as Record<string, unknown>;
  const results = Array.isArray(raw.results)
    ? raw.results.map(toFile).filter((item): item is SearchFileResult => item !== null)
    : [];
  return {
    enabled: raw.enabled === true,
    building: raw.building === true,
    indexed: count(raw.indexed),
    total: count(raw.total),
    capped: raw.capped === true,
    results,
  };
}

export function splitRanges(text: string, ranges: [number, number][]): Segment[] {
  const clamped: [number, number][] = [];
  for (const [rawStart, rawEnd] of ranges) {
    const start = Math.max(0, Math.min(text.length, rawStart));
    const end = Math.max(0, Math.min(text.length, rawEnd));
    if (end > start) clamped.push([start, end]);
  }
  clamped.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const merged: [number, number][] = [];
  for (const span of clamped) {
    const last = merged[merged.length - 1];
    if (last && span[0] <= last[1]) {
      last[1] = Math.max(last[1], span[1]);
    } else {
      merged.push([span[0], span[1]]);
    }
  }
  const out: Segment[] = [];
  let cursor = 0;
  for (const [start, end] of merged) {
    if (start > cursor) out.push({ text: text.slice(cursor, start), hit: false });
    out.push({ text: text.slice(start, end), hit: true });
    cursor = end;
  }
  if (cursor < text.length) out.push({ text: text.slice(cursor), hit: false });
  return out.length > 0 ? out : [{ text, hit: false }];
}

export function splitSearchPath(path: string): { name: string; directory: string } {
  const slash = path.lastIndexOf("/");
  if (slash < 0) return { name: path, directory: "" };
  return { name: path.slice(slash + 1), directory: path.slice(0, slash) };
}

export function formatResultSummary(res: FulltextResponse, query: string): string {
  const trimmed = query.trim();
  const parts: string[] = [];
  if (res.building) parts.push(`已索引 ${res.indexed}/${res.total}`);
  if (trimmed) {
    if (res.results.length === 0) {
      parts.push("没有匹配的内容");
    } else {
      const total = res.results.reduce((sum, item) => sum + item.matches, 0);
      parts.push(`${res.results.length} 个文件，${total} 处匹配`);
    }
  } else if (!res.building) {
    parts.push(`共 ${res.total} 个文件`);
  }
  if (res.capped) parts.push("索引已达上限");
  return parts.join(" · ");
}
