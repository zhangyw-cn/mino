import { chat } from "./chat-client";

declare global {
  var Mino: unknown;
}

export function installChat(target: { Mino?: unknown }): void {
  const current = target.Mino;
  if (current !== null && typeof current === "object" && !Array.isArray(current)) {
    (current as { chat: typeof chat }).chat = chat;
    return;
  }
  target.Mino = { chat };
}

installChat(globalThis);
