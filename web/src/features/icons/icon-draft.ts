import type { IconCatalog, IconMark, IconState, WorkspaceIcon } from "../../lib/api";

export const ICON_TEXT_ERROR = "图标文字须为 1–2 个字母或数字";

export type IconDraft =
  | { mode: "auto" }
  | { mode: "custom"; color: string; mark: IconMark };

export function iconDraftFromState(icon: IconState): IconDraft {
  if (icon.mode === "auto") return { mode: "auto" };
  return { mode: "custom", color: icon.color, mark: icon.mark };
}

export function isIconTextValid(text: string): boolean {
  return /^[\p{L}\p{N}]{1,2}$/u.test(text);
}

export function toWorkspaceIcon(draft: IconDraft): WorkspaceIcon {
  if (draft.mode === "auto") return { mode: "auto" };
  if (draft.mark.kind === "glyph") {
    return { mode: "custom", color: draft.color, glyph: draft.mark.value };
  }
  return { mode: "custom", color: draft.color, text: draft.mark.value };
}

export function iconPreviewHref(draft: IconDraft, variant: "tab" | "app"): string | null {
  const params = new URLSearchParams();
  if (draft.mode === "auto") {
    params.set("mode", "auto");
  } else {
    if (draft.mark.kind === "text" && !isIconTextValid(draft.mark.value)) return null;
    params.set("mode", "custom");
    params.set("color", draft.color);
    if (draft.mark.kind === "glyph") {
      params.set("glyph", draft.mark.value);
    } else {
      params.set("text", draft.mark.value);
    }
  }
  params.set("variant", variant);
  return `/api/icon/preview.svg?${params.toString()}`;
}

function pickOption<T>(
  options: T[],
  current: string | null,
  idOf: (option: T) => string,
  random: () => number,
): T | null {
  if (options.length === 0) return null;
  const candidates =
    options.length > 1 && current !== null
      ? options.filter((option) => idOf(option) !== current)
      : options;
  if (candidates.length === 0) return null;
  const sample = Math.min(Math.max(random(), 0), 0.999999999);
  const index = Math.floor(sample * candidates.length);
  return candidates[Math.min(index, candidates.length - 1)];
}

export function shuffleIconDraft(
  draft: IconDraft,
  catalog: IconCatalog,
  random: () => number = Math.random,
): IconDraft {
  if (draft.mode === "auto") {
    const color = pickOption(catalog.colors, null, (option) => option.id, random);
    const glyph = pickOption(catalog.glyphs, null, (option) => option.id, random);
    if (!color || !glyph) return draft;
    return {
      mode: "custom",
      color: color.id,
      mark: { kind: "glyph", value: glyph.id },
    };
  }
  const color = pickOption(catalog.colors, draft.color, (option) => option.id, random);
  if (!color) return draft;
  if (draft.mark.kind === "text") {
    return {
      mode: "custom",
      color: color.id,
      mark: { kind: "text", value: draft.mark.value },
    };
  }
  const glyph = pickOption(catalog.glyphs, draft.mark.value, (option) => option.id, random);
  if (!glyph) return draft;
  return {
    mode: "custom",
    color: color.id,
    mark: { kind: "glyph", value: glyph.id },
  };
}
