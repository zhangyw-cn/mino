import { describe, expect, it, vi } from "vitest";
import {
  collectDirPaths,
  fetchConfig,
  patchConfig,
  pruneExpandedPaths,
  type TreeNode,
} from "./api";

const root: TreeNode = {
  name: "",
  path: "",
  type: "dir",
  children: [
    {
      name: "docs",
      path: "docs",
      type: "dir",
      children: [
        {
          name: "api",
          path: "docs/api",
          type: "dir",
          children: [
            { name: "spec.md", path: "docs/api/spec.md", type: "file", children: [] },
          ],
        },
        { name: "sample.md", path: "docs/sample.md", type: "file", children: [] },
      ],
    },
    { name: "hello.html", path: "hello.html", type: "file", children: [] },
  ],
};

describe("collectDirPaths", () => {
  it("returns nested directories and excludes the virtual root and files", () => {
    expect(collectDirPaths(root)).toEqual(["docs", "docs/api"]);
  });

  it("returns an empty list for null", () => {
    expect(collectDirPaths(null)).toEqual([]);
    expect(collectDirPaths(undefined)).toEqual([]);
  });
});

describe("pruneExpandedPaths", () => {
  it("keeps the virtual root, keeps live dirs, and drops missing dirs", () => {
    expect(pruneExpandedPaths(["", "docs", "gone", "docs/api"], ["docs", "docs/api"])).toEqual(
      new Set(["", "docs", "docs/api"]),
    );
  });

  it("always includes the virtual root even when expanded was empty", () => {
    expect(pruneExpandedPaths([], ["docs"])).toEqual(new Set([""]));
  });
});

describe("config api", () => {
  it("reads previewWidth and posts only the keys it was given", async () => {
    const calls: { url: string; method: string; body: string | null }[] = [];
    vi.stubGlobal(
      "fetch",
      (input: RequestInfo | URL, init?: RequestInit) => {
        calls.push({
          url: String(input),
          method: init?.method ?? "GET",
          body: typeof init?.body === "string" ? init.body : null,
        });
        const payload =
          (init?.method ?? "GET") === "PATCH"
            ? { name: "demo", port: 9, host: "127.0.0.1", ignore: ["tmp/**"], previewWidth: "full" }
            : { name: "demo", port: 9, host: "127.0.0.1", ignore: [], previewWidth: "nope" };
        return Promise.resolve(
          new Response(JSON.stringify(payload), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          }),
        );
      },
    );

    await expect(fetchConfig()).resolves.toMatchObject({ previewWidth: "wide", ignore: [] });
    await patchConfig({ previewWidth: "full" });
    expect(calls[1]).toMatchObject({
      url: "/api/config",
      method: "PATCH",
      body: JSON.stringify({ previewWidth: "full" }),
    });

    vi.unstubAllGlobals();
  });

  it("throws the server error string", async () => {
    vi.stubGlobal("fetch", () =>
      Promise.resolve(
        new Response(JSON.stringify({ error: "名称不能为空" }), { status: 400 }),
      ),
    );
    await expect(patchConfig({ name: " " })).rejects.toThrow("名称不能为空");
    vi.unstubAllGlobals();
  });
});
