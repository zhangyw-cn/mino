import { http } from "./http-client";

declare global {
  var Mino: unknown;
}

export function installHttp(target: { Mino?: unknown }): void {
  const current = target.Mino;
  if (current !== null && typeof current === "object" && !Array.isArray(current)) {
    (current as { http: typeof http }).http = http;
    return;
  }
  target.Mino = { http };
}

installHttp(globalThis);