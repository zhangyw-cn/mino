import { toFulltextResponse, type FulltextResponse } from "./fulltext";
import { parsePreviewWidth, type PreviewWidth } from "./preview-width";

export type WorkspaceConfig = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
  previewWidth: PreviewWidth;
  fulltextIndex: boolean;
  fulltextMaxFileBytes: number;
  fulltextMaxTotalBytes: number;
};

type ConfigResponse = {
  name?: string;
  port?: number;
  host?: string;
  ignore?: string[] | null;
  previewWidth?: unknown;
  fulltextIndex?: boolean;
  fulltextMaxFileBytes?: number;
  fulltextMaxTotalBytes?: number;
  error?: string;
};

function toWorkspaceConfig(body: ConfigResponse): WorkspaceConfig {
  return {
    name: body.name ?? "",
    port: typeof body.port === "number" ? body.port : 0,
    host: body.host ?? "",
    ignore: Array.isArray(body.ignore) ? body.ignore : [],
    previewWidth: parsePreviewWidth(body.previewWidth),
    fulltextIndex: body.fulltextIndex === true,
    fulltextMaxFileBytes:
      typeof body.fulltextMaxFileBytes === "number" ? body.fulltextMaxFileBytes : 4194304,
    fulltextMaxTotalBytes:
      typeof body.fulltextMaxTotalBytes === "number" ? body.fulltextMaxTotalBytes : 209715200,
  };
}

async function configError(response: Response): Promise<Error> {
  try {
    const body = (await response.json()) as ConfigResponse;
    if (body.error) return new Error(body.error);
  } catch {
    /* response had no JSON error */
  }
  return new Error(`HTTP ${response.status}`);
}

export async function fetchConfig(signal?: AbortSignal): Promise<WorkspaceConfig> {
  const response = await fetch("/api/config", { signal });
  if (!response.ok) throw await configError(response);
  return toWorkspaceConfig((await response.json()) as ConfigResponse);
}

export async function patchConfig(
  body: Partial<WorkspaceConfig>,
): Promise<WorkspaceConfig> {
  const response = await fetch("/api/config", {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw await configError(response);
  return toWorkspaceConfig((await response.json()) as ConfigResponse);
}

export type LLMModel = {
  id: string;
  name: string;
};

export type LLMSettings = {
  displayName: string;
  baseUrl: string;
  protocol: string;
  keyConfigured: boolean;
  defaultModel: string;
  models: LLMModel[];
};

export type LLMSaveBody = {
  displayName: string;
  baseUrl: string;
  protocol: string;
  defaultModel: string;
  models: LLMModel[];
  apiKey?: string | null;
};

function toLLMSettings(body: Partial<LLMSettings> | null | undefined): LLMSettings {
  return {
    displayName: body?.displayName ?? "",
    baseUrl: body?.baseUrl ?? "",
    protocol: body?.protocol || "openai-completions",
    keyConfigured: body?.keyConfigured === true,
    defaultModel: body?.defaultModel ?? "",
    models: Array.isArray(body?.models) ? body.models : [],
  };
}

export async function fetchLLMSettings(signal?: AbortSignal): Promise<LLMSettings> {
  const response = await fetch("/api/dev/llm/settings", { signal });
  if (!response.ok) throw await configError(response);
  return toLLMSettings((await response.json()) as LLMSettings);
}

export async function putLLMSettings(body: LLMSaveBody): Promise<LLMSettings> {
  const payload: Record<string, unknown> = {
    displayName: body.displayName,
    baseUrl: body.baseUrl,
    protocol: body.protocol,
    defaultModel: body.defaultModel,
    models: body.models,
  };
  if (Object.prototype.hasOwnProperty.call(body, "apiKey")) payload.apiKey = body.apiKey;
  const response = await fetch("/api/dev/llm/settings", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw await configError(response);
  return toLLMSettings((await response.json()) as LLMSettings);
}

export type TreeNode = {
  name: string;
  path: string;
  type: "file" | "dir";
  children?: TreeNode[];
};

export type WorkspaceMeta = {
  name: string;
  watchEnabled: boolean;
  fulltext: boolean;
};

export function flattenFiles(node: TreeNode | null | undefined, out: string[] = []): string[] {
  if (!node) return out;
  if (node.type === "file" && node.path) out.push(node.path);
  for (const child of node.children || []) flattenFiles(child, out);
  return out;
}

export function collectDirPaths(node: TreeNode | null | undefined, out: string[] = []): string[] {
  if (!node) return out;
  if (node.type === "dir" && node.path) out.push(node.path);
  for (const child of node.children || []) collectDirPaths(child, out);
  return out;
}

export function pruneExpandedPaths(
  expanded: Iterable<string>,
  dirPaths: Iterable<string>,
): Set<string> {
  const allowed = new Set(dirPaths);
  const next = new Set<string>([""]);
  for (const path of expanded) {
    if (path && allowed.has(path)) next.add(path);
  }
  return next;
}

export function ancestorPaths(path: string): string[] {
  const parts = path.split("/");
  const ancestors = [""];
  for (let i = 0; i < parts.length - 1; i += 1) {
    ancestors.push(parts.slice(0, i + 1).join("/"));
  }
  return ancestors;
}

export async function fetchTree(signal?: AbortSignal): Promise<TreeNode> {
  const response = await fetch("/api/tree", { signal });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return response.json() as Promise<TreeNode>;
}

export async function fetchMeta(signal?: AbortSignal): Promise<WorkspaceMeta> {
  const response = await fetch("/api/meta", { signal });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return response.json() as Promise<WorkspaceMeta>;
}

export async function fetchFulltext(
  q: string,
  signal?: AbortSignal,
): Promise<FulltextResponse> {
  const response = await fetch(`/api/fulltext?q=${encodeURIComponent(q)}`, { signal });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return toFulltextResponse(await response.json());
}
