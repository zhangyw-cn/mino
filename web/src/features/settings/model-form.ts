import type { LLMSaveBody } from "../../lib/api";

export type ModelRow = {
  id: string;
  name: string;
};

export function keyLine(keyConfigured: boolean, keyInput: string, clearKey: boolean): string {
  if (keyInput.trim() !== "") return "保存后替换密钥";
  if (clearKey) return "保存后删除密钥";
  if (keyConfigured) return "已填写";
  return "未填写";
}

export function prepareRows(
  rows: ModelRow[],
  defaultIndex: number,
): { rows: ModelRow[]; defaultModel: string } | { error: string } {
  const trimmed = rows.map((row) => ({ id: row.id.trim(), name: row.name.trim() }));
  const kept: { row: ModelRow; index: number }[] = [];
  trimmed.forEach((row, index) => {
    if (row.id === "" && row.name === "") return;
    kept.push({ row, index });
  });

  const defaultDropped =
    defaultIndex >= 0 &&
    defaultIndex < trimmed.length &&
    trimmed[defaultIndex].id === "" &&
    trimmed[defaultIndex].name === "";
  const keptDefault = kept.find((item) => item.index === defaultIndex);
  let defaultModel = "";
  if (kept.length > 0 && defaultDropped) defaultModel = kept[0].row.id;
  else if (keptDefault) defaultModel = keptDefault.row.id;

  for (const item of kept) {
    if (item.row.id === "" || item.row.name === "") {
      return { error: "模型 ID 和名称都要填写" };
    }
  }
  for (const item of kept) {
    if (/\s/u.test(item.row.id)) return { error: "模型 ID 无效" };
  }
  const seen = new Set<string>();
  for (const item of kept) {
    if (seen.has(item.row.id)) return { error: "模型 ID 不能重复" };
    seen.add(item.row.id);
  }
  return { rows: kept.map((item) => item.row), defaultModel };
}

export function savePayload(input: {
  displayName: string;
  baseUrl: string;
  protocol: string;
  keyInput: string;
  clearKey: boolean;
  rows: ModelRow[];
  defaultIndex: number;
}): { body: LLMSaveBody } | { error: string } {
  const prepared = prepareRows(input.rows, input.defaultIndex);
  if ("error" in prepared) return { error: prepared.error };
  const body: LLMSaveBody = {
    displayName: input.displayName.trim(),
    baseUrl: input.baseUrl.trim(),
    protocol: input.protocol,
    defaultModel: prepared.defaultModel,
    models: prepared.rows,
  };
  const key = input.keyInput.trim();
  if (key !== "") body.apiKey = key;
  else if (input.clearKey) body.apiKey = null;
  return { body };
}
