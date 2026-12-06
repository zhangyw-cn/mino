import { useId } from "react";
import { keyLine } from "./model-form";
import { SettingsField } from "./SettingsField";
import { SettingsGroup } from "./SettingsGroup";
import { useSettingsSession } from "./SettingsSession";

const PROTOCOLS = [
  { value: "openai-completions", label: "OpenAI" },
  { value: "anthropic-messages", label: "Anthropic" },
] as const;

export function ModelSettings() {
  const session = useSettingsSession();
  const protocolLabelId = useId();
  const line = keyLine(session.keyConfigured, session.keyInput, session.clearKey);
  return (
    <form
      className="flex flex-col gap-5"
      onSubmit={(event) => {
        event.preventDefault();
        void session.saveModel();
      }}
    >
      <SettingsGroup title="连接">
        <div className="flex flex-col gap-3">
          <SettingsField label="显示名" caption="这套连接在设置里的名字。">
            <input
              className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
              value={session.displayName}
              disabled={session.modelSaving}
              onChange={(event) => session.editDisplayName(event.target.value)}
            />
          </SettingsField>
          <SettingsField label="API 地址" caption="OpenAI 兼容填到 /v1。Anthropic 填源站根。">
            <input
              className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
              value={session.baseUrl}
              disabled={session.modelSaving}
              onChange={(event) => session.editBaseUrl(event.target.value)}
            />
          </SettingsField>
          <SettingsField
            label="协议"
            labelId={protocolLabelId}
            caption="OpenAI 走 Chat Completions。Anthropic 走 Messages。"
          >
            <div
              role="radiogroup"
              aria-labelledby={protocolLabelId}
              className="flex h-settings w-fit overflow-hidden rounded-control border border-line"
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
          </SettingsField>
          <SettingsField
            label="API 密钥"
            caption="只写在本机。留空表示不修改。"
            after={
              <>
                <p className="mt-1 text-caption text-muted">{line}</p>
                {line === "已填写" ? (
                  <button
                    type="button"
                    className="mino-chrome-button mt-2 h-settings w-fit rounded-control border border-line px-2.5"
                    disabled={session.modelSaving}
                    onClick={session.clearStoredKey}
                  >
                    清除密钥
                  </button>
                ) : null}
              </>
            }
          >
            <input
              className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
              type="password"
              autoComplete="new-password"
              value={session.keyInput}
              disabled={session.modelSaving}
              onChange={(event) => session.editKey(event.target.value)}
            />
          </SettingsField>
        </div>
      </SettingsGroup>
      <div className="flex flex-col gap-3">
        <div className="text-body text-fg">模型</div>
        {session.modelRows.map((row, index) => (
          <div key={row.key} className="rounded-[8px] border border-split bg-subtle p-3">
            <div className="grid grid-cols-1 gap-2 @min-[560px]:grid-cols-2 @min-[560px]:gap-3">
              <label className="flex flex-col gap-2 text-body text-fg">
                模型 ID
                <input
                  className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                  value={row.id}
                  disabled={session.modelSaving}
                  onChange={(event) => session.editModelId(index, event.target.value)}
                />
              </label>
              <label className="flex flex-col gap-2 text-body text-fg">
                名称
                <input
                  className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                  value={row.name}
                  disabled={session.modelSaving}
                  onChange={(event) => session.editModelName(index, event.target.value)}
                />
              </label>
            </div>
            <div className="mt-2 flex gap-2">
              <label
                className={`mino-segment flex h-settings w-fit items-center rounded-control border border-line px-2.5 ${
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
                className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
                disabled={session.modelSaving}
                onClick={() => session.deleteModel(index)}
              >
                删除
              </button>
            </div>
          </div>
        ))}
        <button
          type="button"
          className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
          disabled={session.modelSaving}
          onClick={session.addModel}
        >
          添加模型
        </button>
        <p className="text-caption text-muted">
          每条包含模型 ID 和显示名。对话使用标为默认的那一条。
        </p>
      </div>
      <div className="flex flex-col gap-1">
        <button
          type="submit"
          className="mino-chrome-button h-settings w-fit rounded-control border border-line px-2.5"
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
