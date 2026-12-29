import { useId } from "react";
import { SettingsField } from "../settings/SettingsField";
import { SettingsGroup } from "../settings/SettingsGroup";
import { useSettingsSession } from "../settings/SettingsSession";
import { iconPreviewHref } from "./icon-draft";

const PREVIEWS = [
  { key: "big", alt: "大预览", label: "大预览", size: 64, variant: "app" },
  { key: "16", alt: "16px", label: "16px", size: 16, variant: "tab" },
  { key: "32", alt: "32px", label: "32px", size: 32, variant: "tab" },
  { key: "desktop", alt: "桌面", label: "桌面", size: 128, variant: "app" },
] as const;

const BUTTON_CLASS =
  "mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5";

export function IconSettings() {
  const session = useSettingsSession();
  const modeLabelId = useId();
  const { current, catalog, error, onRetry } = session.iconData;
  const ready = Boolean(current && catalog);
  const disabled = !ready || session.saving;
  const custom = session.iconDraft.mode === "custom" ? session.iconDraft : null;
  const effectiveColor = custom ? custom.color : current?.color;
  const effectiveMark = custom ? custom.mark : current?.mark;
  const textValue =
    session.iconDraft.mode === "custom" &&
    session.iconDraft.mark.kind === "text"
      ? session.iconDraft.mark.value
      : "";

  return (
    <SettingsGroup title="图标">
      {error ? (
        <div>
          <p role="alert">无法读取图标设置</p>
          <button type="button" className={`${BUTTON_CLASS} mt-2`} onClick={onRetry}>
            重试
          </button>
        </div>
      ) : null}
      {!ready && !error ? (
        <p className="text-caption text-muted">正在读取图标设置…</p>
      ) : null}
      <div className="mt-3 flex flex-col gap-3">
        <div className="flex flex-wrap items-end gap-4">
          {PREVIEWS.map((preview) => {
            const href = iconPreviewHref(session.iconDraft, preview.variant);
            return (
              <figure key={preview.key} className="flex flex-col items-center gap-1">
                <img
                  src={href ?? undefined}
                  width={preview.size}
                  height={preview.size}
                  alt={preview.alt}
                  style={{ width: preview.size, height: preview.size }}
                />
                <figcaption className="text-caption text-muted">{preview.label}</figcaption>
              </figure>
            );
          })}
        </div>
        <div className="flex flex-col gap-2">
          <span id={modeLabelId} className="text-body text-fg">
            模式
          </span>
          <div
            role="radiogroup"
            aria-labelledby={modeLabelId}
            className="flex h-settings w-fit overflow-hidden rounded-control border border-line"
          >
            <label
              className={`mino-segment flex items-center border-r border-line px-2 ${
                session.iconDraft.mode === "auto" ? "mino-selected" : ""
              }`}
            >
              <input
                className="sr-only"
                type="radio"
                name="icon-mode"
                value="auto"
                checked={session.iconDraft.mode === "auto"}
                disabled={disabled}
                onChange={() => session.setIconAuto()}
              />
              跟随名称
            </label>
            <label
              className={`mino-segment flex items-center px-2 ${
                session.iconDraft.mode === "custom" ? "mino-selected" : ""
              }`}
            >
              <input
                className="sr-only"
                type="radio"
                name="icon-mode"
                value="custom"
                checked={session.iconDraft.mode === "custom"}
                disabled={disabled}
                onChange={() => session.setIconCustom()}
              />
              自定义
            </label>
          </div>
        </div>
        {catalog ? (
          <>
            <div className="flex flex-col gap-2">
              <span className="text-body text-fg">底色</span>
              <div role="group" aria-label="底色" className="flex flex-wrap gap-2">
                {catalog.colors.map((color) => {
                  const selected = effectiveColor === color.id;
                  return (
                    <button
                      key={color.id}
                      type="button"
                      aria-label={color.label}
                      title={color.label}
                      aria-pressed={selected}
                      disabled={disabled}
                      className={`size-6 rounded-control border ${
                        selected ? "border-accent ring-2 ring-accent" : "border-line"
                      }`}
                      style={{ backgroundColor: color.value }}
                      onClick={() => session.selectIconColor(color.id)}
                    />
                  );
                })}
              </div>
            </div>
            <div className="flex flex-col gap-2">
              <span className="text-body text-fg">图形</span>
              <div role="group" aria-label="图形" className="flex flex-wrap gap-2">
                {catalog.glyphs.map((glyph) => {
                  const selected =
                    effectiveMark?.kind === "glyph" && effectiveMark.value === glyph.id;
                  return (
                    <button
                      key={glyph.id}
                      type="button"
                      aria-label={glyph.label}
                      title={glyph.label}
                      aria-pressed={selected}
                      disabled={disabled}
                      className={`grid size-7 place-items-center rounded-control border ${
                        selected ? "border-accent bg-selected" : "border-line"
                      }`}
                      onClick={() => session.selectIconGlyph(glyph.id)}
                    >
                      <svg
                        viewBox="0 0 256 256"
                        width={16}
                        height={16}
                        fill="currentColor"
                        aria-hidden="true"
                      >
                        <path d={glyph.path} />
                      </svg>
                    </button>
                  );
                })}
              </div>
            </div>
          </>
        ) : null}
        <SettingsField
          label="图标文字"
          caption="1–2 个 Unicode 字母或数字。"
          error={session.iconTextError}
        >
          <input
            className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
            value={textValue}
            disabled={disabled}
            aria-invalid={session.iconTextError ? true : undefined}
            onChange={(event) => session.editIconText(event.target.value)}
          />
        </SettingsField>
        <div className="flex gap-2">
          <button type="button" className={BUTTON_CLASS} disabled={disabled} onClick={session.shuffleIcon}>
            换一个
          </button>
          <button
            type="button"
            className={BUTTON_CLASS}
            disabled={disabled}
            onClick={session.setIconAuto}
          >
            恢复默认
          </button>
        </div>
        <p className="text-caption text-muted">
          保存后立即用于这个工作区的标签页和安装入口。名称的修改仍在重启后生效，跟随名称的图标也会一起更新。
        </p>
        <p className="text-caption text-muted">
          已安装的桌面入口可能仍显示旧图标，移除后重新安装可以更新。
        </p>
      </div>
    </SettingsGroup>
  );
}
