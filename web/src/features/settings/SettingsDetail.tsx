import type { ReactNode } from "react";
import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";
import { ModelSettings } from "./ModelSettings";
import { useSettingsSession } from "./SettingsSession";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];

export type SettingsDetailProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  concealed: boolean;
};

function Field({
  label,
  caption,
  children,
}: {
  label: string;
  caption: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      <label className="flex flex-col gap-1">
        {label}
        {children}
      </label>
      <p className="text-caption text-muted">{caption}</p>
    </div>
  );
}

export function SettingsDetail({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  concealed,
}: SettingsDetailProps) {
  const session = useSettingsSession();
  const title =
    session.category === "preview" ? "预览" : session.category === "workspace" ? "工作区" : "模型";

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-canvas" hidden={concealed} inert={concealed}>
      <div className="flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg">
        <span>{title}</span>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {session.category === "preview" ? (
          <div className="flex flex-col gap-1 px-3 py-2 text-ui text-fg">
            <span id="preview-width-label">预览宽度</span>
            <div
              role="radiogroup"
              aria-labelledby="preview-width-label"
              className="flex h-control w-fit overflow-hidden rounded-control border border-line"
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
            <p className="text-caption text-muted">立刻用于所有 Markdown 文件。</p>
            {widthError ? <p role="alert">{widthError}</p> : null}
          </div>
        ) : session.category === "model" ? (
          !session.llm ? (
            session.llmError ? (
              <div className="px-3 py-2 text-ui text-fg">
                <p role="alert">{session.llmError}</p>
                <button
                  type="button"
                  className="mino-chrome-button mt-2 h-control rounded-control border border-line px-2"
                  onClick={session.onLLMRetry}
                >
                  重试
                </button>
              </div>
            ) : null
          ) : (
            <ModelSettings />
          )
        ) : !session.workspace ? (
          session.loadError ? (
            <div className="px-3 py-2 text-ui text-fg">
              <p role="alert">{session.loadError}</p>
              <button
                type="button"
                className="mino-chrome-button mt-2 h-control rounded-control border border-line px-2"
                onClick={session.onRetry}
              >
                重试
              </button>
            </div>
          ) : null
        ) : (
          <form
            className="flex flex-col gap-3 px-3 py-2 text-ui text-fg"
            onSubmit={(event) => {
              event.preventDefault();
              void session.save();
            }}
          >
            <Field label="名称" caption="命令中心里显示的工作区名。">
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.name}
                disabled={session.saving}
                onChange={(event) => session.editName(event.target.value)}
              />
            </Field>
            <Field label="端口" caption="0 到 65535。0 表示启动时自选。">
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.port}
                inputMode="numeric"
                disabled={session.saving}
                onChange={(event) => session.editPort(event.target.value)}
              />
            </Field>
            <Field label="监听地址" caption="非本机地址会把工作台暴露到网络上。">
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.host}
                disabled={session.saving}
                onChange={(event) => session.editHost(event.target.value)}
              />
            </Field>
            <Field label="忽略规则" caption="每行一条 glob。空行会丢掉。">
              <textarea
                rows={4}
                className="rounded-control border border-line bg-canvas px-2 py-1"
                value={session.ignoreText}
                disabled={session.saving}
                onChange={(event) => session.editIgnore(event.target.value)}
              />
            </Field>
            <div className="flex flex-col gap-1">
              <button
                type="submit"
                className="mino-chrome-button h-control rounded-control border border-line px-2"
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
    </div>
  );
}
