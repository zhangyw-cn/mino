import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";
import { useSettingsSession } from "./SettingsSession";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];

export type SettingsDetailProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  concealed: boolean;
};

export function SettingsDetail({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  concealed,
}: SettingsDetailProps) {
  const session = useSettingsSession();
  const title = session.category === "preview" ? "预览" : "工作区";

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-canvas" hidden={concealed} inert={concealed}>
      <div className="flex h-header shrink-0 items-center border-b border-split bg-subtle px-2 text-ui text-fg">
        <span>{title}</span>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {session.category === "preview" ? (
          <fieldset className="flex flex-col gap-1 px-3 py-2 text-ui text-fg">
            <legend className="text-caption text-muted">预览宽度</legend>
            {WIDTHS.map((mode) => (
              <label key={mode} className="flex items-center gap-2">
                <input
                  type="radio"
                  name="preview-width"
                  value={mode}
                  checked={previewWidth === mode}
                  onChange={() => onPreviewWidthChange(mode)}
                />
                {WIDTH_LABELS[mode]}
              </label>
            ))}
            {widthError ? <p role="alert">{widthError}</p> : null}
          </fieldset>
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
            <label className="flex flex-col gap-1">
              名称
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.name}
                disabled={session.saving}
                onChange={(event) => session.editName(event.target.value)}
              />
            </label>
            <label className="flex flex-col gap-1">
              端口
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={session.port}
                inputMode="numeric"
                disabled={session.saving}
                onChange={(event) => session.editPort(event.target.value)}
              />
            </label>
            <div className="flex flex-col gap-1">
              <label className="flex flex-col gap-1">
                监听地址
                <input
                  className="h-control rounded-control border border-line bg-canvas px-2"
                  value={session.host}
                  disabled={session.saving}
                  onChange={(event) => session.editHost(event.target.value)}
                />
              </label>
              <span className="text-caption text-muted">非本机地址会把工作台暴露到网络上。</span>
            </div>
            <label className="flex flex-col gap-1">
              忽略规则
              <textarea
                rows={4}
                className="rounded-control border border-line bg-canvas px-2 py-1"
                value={session.ignoreText}
                disabled={session.saving}
                onChange={(event) => session.editIgnore(event.target.value)}
              />
            </label>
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
