import { useEffect, useId, useRef, type Ref } from "react";
import { Icon } from "../../components/Icon";
import { ScrollArea } from "../../components/ScrollArea";
import { IconSettings } from "../icons/IconSettings";
import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";
import { ModelSettings } from "./ModelSettings";
import { SettingsField } from "./SettingsField";
import { SettingsGroup } from "./SettingsGroup";
import { useSettingsSession } from "./SettingsSession";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];

export type SettingsDetailProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  concealed: boolean;
  onCollapse: () => void;
  pageRef?: Ref<HTMLDivElement>;
};

export function SettingsDetail({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  concealed,
  onCollapse,
  pageRef,
}: SettingsDetailProps) {
  const session = useSettingsSession();
  const previewWidthLabelId = useId();
  const focusRequest = session.focusRequest;
  const seenFocus = useRef(0);
  useEffect(() => {
    if (session.category !== "workspace" || !focusRequest) return;
    if (focusRequest.nonce === seenFocus.current) return;
    seenFocus.current = focusRequest.nonce;
    const page = document.getElementById("settings-page");
    page?.querySelector<HTMLElement>('[data-field="fulltext-index"]')?.focus();
  }, [session.category, focusRequest]);
  const title =
    session.category === "preview" ? "预览" : session.category === "workspace" ? "工作区" : "模型";

  return (
    <div
      id="settings-page"
      ref={pageRef}
      role="region"
      aria-label="设置页"
      className="flex min-h-0 flex-1 flex-col bg-canvas"
      hidden={concealed}
      inert={concealed}
    >
      <div className="flex h-header shrink-0 items-center justify-end px-2">
        <button
          type="button"
          className="mino-icon-button grid size-6 place-items-center rounded-icon text-fg"
          aria-label="Collapse settings"
          title="Collapse settings"
          onClick={onCollapse}
        >
          <Icon name="collapse" size={16} />
        </button>
      </div>
      <ScrollArea wrapperClassName="min-h-0 flex-1" className="h-full overflow-y-auto">
        <div className="@container mx-auto flex w-[min(800px,calc(100%-48px))] flex-col gap-5 py-4 text-ui text-fg">
          <h2 className="text-prose font-semibold text-fg">{title}</h2>
          {session.category === "preview" ? (
            <SettingsGroup title="预览宽度" titleId={previewWidthLabelId} density="label">
              <SettingsField omitLabel label="预览宽度" caption="立刻用于所有 Markdown 文件。" error={widthError}>
                <div
                  role="radiogroup"
                  aria-labelledby={previewWidthLabelId}
                  className="flex h-settings w-fit overflow-hidden rounded-control border border-line"
                >
                  {WIDTHS.map((mode) => (
                    <label
                      key={mode}
                      className={`mino-segment flex items-center border-r border-line px-2 last:border-r-0 ${
                        previewWidth === mode ? "mino-selected" : ""
                      }`}
                    >
                      <input
                        className="sr-only"
                        type="radio"
                        name="preview-width"
                        value={mode}
                        checked={previewWidth === mode}
                        onChange={() => onPreviewWidthChange(mode)}
                      />
                      {WIDTH_LABELS[mode]}
                    </label>
                  ))}
                </div>
              </SettingsField>
            </SettingsGroup>
          ) : session.category === "model" ? (
            session.llmError ? (
              <div>
                <p role="alert">{session.llmError}</p>
                <button
                  type="button"
                  className="mino-chrome-button mt-2 h-settings w-fit rounded-control border border-line px-2.5"
                  onClick={session.onLLMRetry}
                >
                  重试
                </button>
              </div>
            ) : session.llm ? (
              <ModelSettings />
            ) : null
          ) : !session.workspace ? (
            session.loadError ? (
              <div>
                <p role="alert">{session.loadError}</p>
                <button
                  type="button"
                  className="mino-chrome-button mt-2 h-settings w-fit rounded-control border border-line px-2.5"
                  onClick={session.onRetry}
                >
                  重试
                </button>
              </div>
            ) : null
          ) : (
            <form
              className="flex flex-col gap-5 text-fg"
              onSubmit={(event) => {
                event.preventDefault();
                void session.save();
              }}
            >
              <SettingsGroup title="服务">
                <div className="flex flex-col gap-3">
                  <SettingsField label="名称" caption="命令中心里显示的工作区名。重启 mino 后生效。">
                    <input
                      className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                      value={session.name}
                      disabled={session.saving}
                      onChange={(event) => session.editName(event.target.value)}
                    />
                  </SettingsField>
                  <SettingsField label="端口" caption="0 到 65535。0 表示启动时自选。重启 mino 后生效。">
                    <input
                      className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                      value={session.port}
                      inputMode="numeric"
                      disabled={session.saving}
                      onChange={(event) => session.editPort(event.target.value)}
                    />
                  </SettingsField>
                  <SettingsField label="监听地址" caption="非本机地址会把工作台暴露到网络上。重启 mino 后生效。">
                    <input
                      className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                      value={session.host}
                      disabled={session.saving}
                      onChange={(event) => session.editHost(event.target.value)}
                    />
                  </SettingsField>
                </div>
              </SettingsGroup>
              <IconSettings />
              <SettingsGroup title="忽略规则" htmlFor="ignore-rules" density="label">
                <SettingsField omitLabel label="忽略规则" caption="每行一条 glob。空行会丢掉。重启 mino 后生效。">
                  <textarea
                    id="ignore-rules"
                    rows={6}
                    className="w-full rounded-control border border-line bg-canvas px-2.5 py-1"
                    value={session.ignoreText}
                    disabled={session.saving}
                    onChange={(event) => session.editIgnore(event.target.value)}
                  />
                </SettingsField>
              </SettingsGroup>
              <SettingsGroup
                title="全文搜索"
                htmlFor="fulltext-index"
                density="toggle"
                aside={
                  <input
                    id="fulltext-index"
                    data-field="fulltext-index"
                    type="checkbox"
                    className="size-4"
                    checked={session.fulltextIndex}
                    disabled={session.saving}
                    onChange={(event) => session.editFulltextIndex(event.target.checked)}
                  />
                }
              >
                <p className="text-caption text-muted">
                  为 HTML 与 Markdown 建立内容索引，供左侧搜索视图使用。保存后立即生效，无需重启。
                </p>
                <div className="mt-3 flex flex-col gap-3">
                  <SettingsField label="单文件上限" caption="超过这个大小的文件只索引前一段。保存后立即生效。">
                    <input
                      className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                      value={session.fulltextMaxFileBytes}
                      inputMode="numeric"
                      disabled={session.saving}
                      onChange={(event) => session.editFulltextMaxFileBytes(event.target.value)}
                    />
                  </SettingsField>
                  <SettingsField label="总量上限" caption="索引文本的累计上限。保存后立即生效。">
                    <input
                      className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                      value={session.fulltextMaxTotalBytes}
                      inputMode="numeric"
                      disabled={session.saving}
                      onChange={(event) => session.editFulltextMaxTotalBytes(event.target.value)}
                    />
                  </SettingsField>
                </div>
              </SettingsGroup>
              <div className="flex flex-col gap-1">
                <button
                  type="submit"
                  className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
                  disabled={session.saving}
                >
                  保存
                </button>
                <p role="status" className="text-caption text-muted">
                  {session.status}
                </p>
              </div>
            </form>
          )}
        </div>
      </ScrollArea>
    </div>
  );
}
