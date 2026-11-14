import { describe, expect, it } from "vitest";
import { keyLine, prepareRows, savePayload } from "./model-form";

const draft = {
  displayName: "连接",
  baseUrl: "https://example.test/v1",
  protocol: "openai-completions",
  keyInput: "",
  clearKey: false,
  rows: [] as { id: string; name: string }[],
  defaultIndex: -1,
};

const body = {
  displayName: "连接",
  baseUrl: "https://example.test/v1",
  protocol: "openai-completions",
  defaultModel: "",
  models: [] as { id: string; name: string }[],
};

describe("keyLine", () => {
  it("says the stored key is present when the box is empty", () => {
    expect(keyLine(true, "", false)).toBe("已填写");
  });

  it("says a typed key replaces the stored one", () => {
    expect(keyLine(true, " sk ", false)).toBe("保存后替换密钥");
    expect(keyLine(true, " sk ", true)).toBe("保存后替换密钥");
    expect(keyLine(false, " sk ", false)).toBe("保存后替换密钥");
  });

  it("says a clear flag deletes the key when the box is blank", () => {
    expect(keyLine(true, "", true)).toBe("保存后删除密钥");
    expect(keyLine(true, "  ", true)).toBe("保存后删除密钥");
  });

  it("says the key is missing when nothing is stored", () => {
    expect(keyLine(false, "", false)).toBe("未填写");
    expect(keyLine(false, "  ", false)).toBe("未填写");
  });
});

describe("savePayload", () => {
  it("omits apiKey when the box is blank and clear is off", () => {
    const result = savePayload({ ...draft, keyInput: "  ", clearKey: false });
    expect(result).toEqual({ body });
    if (!("body" in result)) throw new Error("missing body");
    expect(result.body).not.toHaveProperty("apiKey");
  });

  it("sends apiKey null when clear is set and the input is empty", () => {
    expect(savePayload({ ...draft, keyInput: "", clearKey: true })).toEqual({
      body: { ...body, apiKey: null },
    });
    expect(savePayload({ ...draft, keyInput: "  ", clearKey: true })).toEqual({
      body: { ...body, apiKey: null },
    });
  });

  it("sends the trimmed key", () => {
    expect(savePayload({ ...draft, keyInput: " sk ", clearKey: false })).toEqual({
      body: { ...body, apiKey: "sk" },
    });
    expect(savePayload({ ...draft, keyInput: " sk ", clearKey: true })).toEqual({
      body: { ...body, apiKey: "sk" },
    });
  });

  it("drops a blank default row and selects the remaining model", () => {
    expect(
      savePayload({
        ...draft,
        rows: [
          { id: "", name: "" },
          { id: "a", name: "A" },
        ],
        defaultIndex: 0,
      }),
    ).toEqual({
      body: {
        ...body,
        defaultModel: "a",
        models: [{ id: "a", name: "A" }],
      },
    });
  });

  it("returns 模型 ID 和名称都要填写 and does not build a body", () => {
    const result = savePayload({
      ...draft,
      rows: [{ id: "a", name: "" }],
      defaultIndex: 0,
    });
    expect(result).toEqual({ error: "模型 ID 和名称都要填写" });
    expect(result).not.toHaveProperty("body");
  });

  it("returns 模型 ID 无效 when an id contains whitespace", () => {
    const result = savePayload({
      ...draft,
      rows: [{ id: "a b", name: "A" }],
      defaultIndex: 0,
    });
    expect(result).toEqual({ error: "模型 ID 无效" });
    expect(result).not.toHaveProperty("body");
  });

  it("returns 模型 ID 不能重复 when two rows share an id", () => {
    const result = savePayload({
      ...draft,
      rows: [
        { id: "a", name: "A" },
        { id: "a", name: "B" },
      ],
      defaultIndex: 0,
    });
    expect(result).toEqual({ error: "模型 ID 不能重复" });
    expect(result).not.toHaveProperty("body");
  });
});

describe("prepareRows", () => {
  it("drops a blank default row and selects the remaining model", () => {
    expect(
      prepareRows(
        [
          { id: "", name: "" },
          { id: "a", name: "A" },
        ],
        0,
      ),
    ).toEqual({
      rows: [{ id: "a", name: "A" }],
      defaultModel: "a",
    });
  });

  it("returns 模型 ID 和名称都要填写 when only one side is filled", () => {
    expect(prepareRows([{ id: "a", name: "" }], 0)).toEqual({
      error: "模型 ID 和名称都要填写",
    });
    expect(prepareRows([{ id: "", name: "A" }], 0)).toEqual({
      error: "模型 ID 和名称都要填写",
    });
  });

  it("returns 模型 ID 无效 for an id that contains whitespace", () => {
    expect(prepareRows([{ id: "a b", name: "A" }], 0)).toEqual({ error: "模型 ID 无效" });
  });

  it("returns 模型 ID 不能重复 when two rows share an id", () => {
    expect(
      prepareRows(
        [
          { id: "a", name: "A" },
          { id: "a", name: "B" },
        ],
        0,
      ),
    ).toEqual({ error: "模型 ID 不能重复" });
  });
});
