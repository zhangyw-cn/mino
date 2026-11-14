import type { ReactNode } from "react";
import { keyLine } from "./model-form";
import { useSettingsSession } from "./SettingsSession";

const PROTOCOLS = [
  { value: "openai-completions", label: "OpenAI" },
  { value: "anthropic-messages", label: "Anthropic" },
] as const;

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

export function ModelSettings() {
  const session = useSettingsSession();
  const line = keyLine(session.keyConfigured, session.keyInput, session.clearKey);
  return (
    <form
      className="flex flex-col gap-3 px-3 py-2 text-ui text-fg"
      onSubmit={(event) => {
        event.preventDefault();
        void session.saveModel();
      }}
    >
      <Field label="显示名" caption="这套连接在设置里的名字。">
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={session.displayName}
          disabled={session.modelSaving}
          onChange={(event) => session.editDisplayName(event.target.value)}
        />
      </Field>
      <Field label="API 地址" caption="OpenAI 兼容填到 /v1。Anthropic 填源站根。">
        <input
          className="h-control rounded-control border border-line bg-canvas px-2"
          value={session.baseUrl}
          disabled={session.modelSaving}
          onChange={(event) => session.editBaseUrl(event.target.value)}
        />
      </Field>
      <div className="flex flex-col gap-1">
        <span id="llm-protocol-label">协议</span>
        <div
          role="radiogroup"
          aria-labelledby="llm-protocol-label"
          className="flex h-control w-fit overflow-hidden rounded-control border border-line"
        >
          {PROTOCOLS.map((item) => (
            <label
              key={item.value}
              className={`mino-segment flex items-center border-r border-line px-2 last:border-r-0 ${
                session.protocol === item.value ? "mino-selected" : ""
              }`}
            >
              <input
                className="sr-only"
                type="radio"
                name="llm-protocol"
                value={item.value}
                checked={session.protocol === item.value}
                disabled={session.modelSaving}
                onChange={() => session.editProtocol(item.value)}
              />
              {item.label}
            </label>
          ))}
        </div>
        <p className="text-caption text-muted">OpenAI 走 Chat Completions。Anthropic 走 Messages。</p>
      </div>
      <div className="flex flex-col gap-1">
        <label className="flex flex-col gap-1">
          API 密钥
          <input
            className="h-control rounded-control border border-line bg-canvas px-2"
            type="password"
            autoComplete="new-password"
            value={session.keyInput}
            disabled={session.modelSaving}
            onChange={(event) => session.editKey(event.target.value)}
          />
        </label>
        <p className="text-caption text-muted">只写在本机。留空表示不修改。</p>
        <p className="text-caption text-muted">{line}</p>
        {line === "已填写" ? (
          <button
            type="button"
            className="mino-chrome-button h-control w-fit rounded-control border border-line px-2"
            disabled={session.modelSaving}
            onClick={session.clearStoredKey}
          >
            清除密钥
          </button>
        ) : null}
      </div>
      <div className="flex flex-col gap-2">
        <div>模型</div>
        {session.modelRows.map((row, index) => (
          <div key={row.key} className="flex flex-wrap items-center gap-2">
            <label className="flex items-center gap-1">
              模型 ID
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={row.id}
                disabled={session.modelSaving}
                onChange={(event) => session.editModelId(index, event.target.value)}
              />
            </label>
            <label className="flex items-center gap-1">
              名称
              <input
                className="h-control rounded-control border border-line bg-canvas px-2"
                value={row.name}
                disabled={session.modelSaving}
                onChange={(event) => session.editModelName(index, event.target.value)}
              />
            </label>
            <label
              className={`mino-segment flex items-center px-2 ${
                index === session.defaultModelIndex ? "mino-selected" : ""
              }`}
            >
              <input
                className="sr-only"
                type="radio"
                name="llm-default-model"
                checked={index === session.defaultModelIndex}
                disabled={session.modelSaving}
                onChange={() => session.selectDefaultModel(index)}
              />
              默认
            </label>
            <button
              type="button"
              className="mino-chrome-button h-control rounded-control border border-line px-2"
              disabled={session.modelSaving}
              onClick={() => session.deleteModel(index)}
            >
              删除
            </button>
          </div>
        ))}
        <button
          type="button"
          className="mino-chrome-button h-control w-fit rounded-control border border-line px-2"
          disabled={session.modelSaving}
          onClick={session.addModel}
        >
          添加模型
        </button>
        <p className="text-caption text-muted">每条包含模型 ID 和显示名。对话使用标为默认的那一条。</p>
      </div>
      <div className="flex flex-col gap-1">
        <button
          type="submit"
          className="mino-chrome-button h-control rounded-control border border-line px-2"
          disabled={session.modelSaving}
        >
          保存
        </button>
        <p role="status" className="text-caption text-muted">
          {session.modelStatus}
        </p>
      </div>
    </form>
  );
}
