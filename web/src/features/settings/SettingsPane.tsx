import { useEffect, useState } from "react";
import type { WorkspaceConfig } from "../../lib/api";
import { WIDTH_LABELS, type PreviewWidth } from "../../lib/preview-width";

const WIDTHS: PreviewWidth[] = ["standard", "wide", "full"];
const IDLE =
  "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。";
const SAVED = "已保存。重启 mino 后生效。";
const PORT_ERROR = "端口须为 0 到 65535 的整数";

export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
};

export type SettingsPaneProps = {
  previewWidth: PreviewWidth;
  onPreviewWidthChange: (width: PreviewWidth) => void;
  widthError: string | null;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
  onSave: (body: WorkspaceSave) => Promise<void>;
};

export function SettingsPane({
  previewWidth,
  onPreviewWidthChange,
  widthError,
  workspace,
  loadError,
  onRetry,
  onSave,
}: SettingsPaneProps) {
  const [name, setName] = useState("");
  const [port, setPort] = useState("");
  const [host, setHost] = useState("");
  const [ignoreText, setIgnoreText] = useState("");
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState(IDLE);

  useEffect(() => {
    if (!workspace) return;
    setName(workspace.name);
    setPort(String(workspace.port));
    setHost(workspace.host);
    setIgnoreText(workspace.ignore.join("\n"));
  }, [workspace]);

  if (!workspace) {
    if (!loadError) return null;
    return (
      <div className="px-3 py-2 text-ui text-fg">
        <p role="alert">{loadError}</p>
        <button
          type="button"
          className="mino-chrome-button mt-2 h-control rounded-control border border-line px-2"
          onClick={onRetry}
        >
          重试
        </button>
      </div>
    );
  }

  function edit(update: () => void) {
    update();
    setStatus(IDLE);
  }

  async function save() {
    const portText = port.trim();
    if (!/^\d+$/.test(portText) || Number(portText) > 65535) {
      setStatus(PORT_ERROR);
      return;
    }
    const ignore = ignoreText
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line !== "");
    setSaving(true);
    setStatus(IDLE);
    try {
      await onSave({
        name: name.trim(),
        port: Number(portText),
        host: host.trim(),
        ignore,
      });
      setStatus(SAVED);
    } catch (error) {
      setStatus(error instanceof Error ? error.message : "无法写入配置");
    } finally {
      setSaving(false);
    }
  }

  return (
    <form
      className="flex flex-col gap-3 px-3 py-2 text-ui text-fg"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <fieldset className="flex flex-col gap-1">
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

      <label className="flex flex-col gap-1">
        名称
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={name}
          disabled={saving}
          onChange={(event) => edit(() => setName(event.target.value))}
        />
      </label>
      <label className="flex flex-col gap-1">
        端口
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={port}
          inputMode="numeric"
          disabled={saving}
          onChange={(event) => edit(() => setPort(event.target.value))}
        />
      </label>
      <div className="flex flex-col gap-1">
        <label className="flex flex-col gap-1">
          监听地址
          <input
            className="h-control rounded-control border border-line bg-canvas px-2"
            value={host}
            disabled={saving}
            onChange={(event) => edit(() => setHost(event.target.value))}
          />
        </label>
        <span className="text-caption text-muted">
          非本机地址会把工作台暴露到网络上。
        </span>
      </div>
      <label className="flex flex-col gap-1">
        忽略规则
        <textarea
          rows={4}
          className="rounded-control border border-line bg-canvas px-2 py-1"
          value={ignoreText}
          disabled={saving}
          onChange={(event) => edit(() => setIgnoreText(event.target.value))}
        />
      </label>
      <div className="flex flex-col gap-1">
        <button
          type="submit"
          className="mino-chrome-button h-control rounded-control border border-line px-2"
          disabled={saving}
        >
          保存
        </button>
        <p role="status" className="text-caption text-muted">
          {status}
        </p>
      </div>
    </form>
  );
}
