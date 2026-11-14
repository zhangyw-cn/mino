import { useSettingsSession, type SettingsCategory } from "./SettingsSession";

const CATEGORIES: { id: SettingsCategory; label: string; caption: string }[] = [
  { id: "preview", label: "预览", caption: "立刻生效" },
  { id: "workspace", label: "工作区", caption: "下次启动" },
  { id: "model", label: "模型", caption: "下次对话" },
];

export function SettingsCategoryList() {
  const { category, setCategory } = useSettingsSession();
  return (
    <div className="flex flex-col">
      {CATEGORIES.map((item) => {
        const selected = category === item.id;
        return (
          <button
            key={item.id}
            type="button"
            aria-label={item.label}
            className={`mino-list-row flex w-full flex-col items-start px-2 py-1.5 text-left ${
              selected ? "mino-selected" : ""
            }`}
            aria-current={selected ? "true" : undefined}
            onClick={() => setCategory(item.id)}
          >
            <span className="text-body text-fg">{item.label}</span>
            <span className="text-caption text-muted">{item.caption}</span>
          </button>
        );
      })}
    </div>
  );
}
