import { describe, expect, it } from "vitest";
import {
  formatResultSummary,
  splitSearchPath,
  splitRanges,
  toFulltextResponse,
  type FulltextResponse,
} from "./fulltext";

const base: FulltextResponse = {
  enabled: true,
  building: false,
  indexed: 3,
  total: 3,
  capped: false,
  results: [],
};

describe("toFulltextResponse", () => {
  it("fills defaults for junk bodies", () => {
    expect(toFulltextResponse(null)).toEqual({
      enabled: false,
      building: false,
      indexed: 0,
      total: 0,
      capped: false,
      results: [],
    });
    expect(toFulltextResponse({ enabled: "yes", indexed: -1 }).enabled).toBe(false);
    expect(toFulltextResponse({ indexed: -1 }).indexed).toBe(0);
  });

  it("drops malformed results and snippets", () => {
    const got = toFulltextResponse({
      enabled: true,
      results: [
        { path: "", matches: 1, snippets: [] },
        { path: "a.md", matches: 2, truncated: true, snippets: [{ text: "x", ranges: [[0, 1]] }, { text: 5 }] },
        null,
      ],
    });
    expect(got.results).toHaveLength(1);
    expect(got.results[0]).toEqual({
      path: "a.md",
      matches: 2,
      truncated: true,
      snippets: [{ text: "x", ranges: [[0, 1]], loc: null }],
    });
  });

  it("keeps only well-formed ranges", () => {
    const got = toFulltextResponse({
      results: [{ path: "a.md", snippets: [{ text: "abcd", ranges: [[1, 3], [3, 3], "x", [2]] }] }],
    });
    expect(got.results[0].snippets[0].ranges).toEqual([[1, 3]]);
  });

  it("drops ranges whose endpoints are not integers", () => {
    const got = toFulltextResponse({
      results: [{
        path: "a.md",
        snippets: [{
          text: "abcd",
          ranges: [[1.5, 3], [0, 2]],
          loc: { line: 0, text: "abcd", ranges: [[1.5, 3], [0, 2]] },
        }],
      }],
    });
    expect(got.results[0].snippets[0].ranges).toEqual([[0, 2]]);
    expect(got.results[0].snippets[0].loc).toEqual({ line: 0, text: "abcd", ranges: [[0, 2]] });
  });

  it("keeps a valid snippet location", () => {
    const got = toFulltextResponse({
      results: [{
        path: "a.md",
        snippets: [{ text: "窗", ranges: [[0, 1]], loc: { line: 0, text: "窗口外的命中", ranges: [[0, 1], [3, 4]] } }],
      }],
    });
    expect(got.results[0].snippets[0].loc).toEqual({
      line: 0,
      text: "窗口外的命中",
      ranges: [[0, 1], [3, 4]],
    });
  });

  it("drops an invalid location and keeps the snippet", () => {
    const got = toFulltextResponse({
      results: [{
        path: "a.md",
        snippets: [
          { text: "甲", ranges: [[0, 1]] },
          { text: "乙", ranges: [], loc: { line: -1, text: "乙", ranges: [[0, 1]] } },
          { text: "丙", ranges: [], loc: { line: 1.5, text: "丙", ranges: [[0, 1]] } },
          { text: "丁", ranges: [], loc: { line: 0, text: "", ranges: [[0, 1]] } },
          { text: "戊", ranges: [], loc: { line: 0, text: 1, ranges: [] } },
        ],
      }],
    });
    expect(got.results[0].snippets.map((item) => item.loc)).toEqual([null, null, null, null, null]);
  });

  it("drops out-of-bounds location ranges and keeps an empty list", () => {
    const got = toFulltextResponse({
      results: [{
        path: "a.md",
        snippets: [{
          text: "窗",
          ranges: [[0, 1]],
          loc: { line: 2, text: "abcd", ranges: [[1, 3], [3, 3], [0, 9], "x"] },
        }],
      }],
    });
    expect(got.results[0].snippets[0].loc).toEqual({ line: 2, text: "abcd", ranges: [[1, 3]] });

    const emptied = toFulltextResponse({
      results: [{
        path: "a.md",
        snippets: [{ text: "窗", ranges: [], loc: { line: 2, text: "abcd", ranges: [[0, 9]] } }],
      }],
    });
    expect(emptied.results[0].snippets[0].loc).toEqual({ line: 2, text: "abcd", ranges: [] });
  });
});

describe("splitRanges", () => {
  it("splits a snippet into hit and plain segments", () => {
    expect(splitRanges("abcdef", [[2, 4]])).toEqual([
      { text: "ab", hit: false },
      { text: "cd", hit: true },
      { text: "ef", hit: false },
    ]);
  });

  it("merges overlapping and sorts reversed ranges", () => {
    // Ranges are half-open UTF-16 offsets, so [1,6) covers "bcdef".
    expect(splitRanges("abcdef", [[4, 6], [1, 3], [2, 4]])).toEqual([
      { text: "a", hit: false },
      { text: "bcdef", hit: true },
    ]);
  });

  it("clamps out-of-bounds and drops empty ranges", () => {
    expect(splitRanges("abc", [[-5, 2], [3, 99], [2, 2]])).toEqual([
      { text: "ab", hit: true },
      { text: "c", hit: false },
    ]);
  });

  it("returns the whole text when nothing matches", () => {
    expect(splitRanges("abc", [])).toEqual([{ text: "abc", hit: false }]);
  });
});

describe("formatResultSummary", () => {
  it("shows progress while building", () => {
    expect(formatResultSummary({ ...base, building: true, indexed: 12, total: 30 }, "")).toBe(
      "已索引 12/30",
    );
  });

  it("joins progress and result counts", () => {
    const res: FulltextResponse = {
      ...base,
      building: true,
      indexed: 12,
      total: 30,
      results: [
        { path: "a.md", matches: 4, truncated: false, snippets: [] },
        { path: "b.md", matches: 5, truncated: false, snippets: [] },
      ],
    };
    expect(formatResultSummary(res, "x")).toBe("已索引 12/30 · 2 个文件，9 处匹配");
  });

  it("reports an empty result set", () => {
    expect(formatResultSummary(base, "nothing")).toBe("没有匹配的内容");
  });

  it("reports the file count for an empty query", () => {
    expect(formatResultSummary({ ...base, total: 30 }, "  ")).toBe("共 30 个文件");
  });

  it("appends the cap notice", () => {
    expect(formatResultSummary({ ...base, capped: true }, "")).toBe("共 3 个文件 · 索引已达上限");
  });
});

describe("splitSearchPath", () => {
  it("splits a nested path, a one-level path, and a root file", () => {
    expect(splitSearchPath("docs/a/sample.md")).toEqual({
      name: "sample.md",
      directory: "docs/a",
    });
    expect(splitSearchPath("docs/sample.md")).toEqual({
      name: "sample.md",
      directory: "docs",
    });
    expect(splitSearchPath("sample.md")).toEqual({ name: "sample.md", directory: "" });
  });
});
