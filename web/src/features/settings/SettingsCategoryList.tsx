import { useId } from "react";
import { useSettingsSession, type SettingsCategory } from "./SettingsSession";

const CATEGORIES: { id: SettingsCategory; label: string; caption: string }[] = [
  { id: "preview", label: "预览", caption: "立刻生效" },
  { id: "workspace", label: "工作区", caption: "保存后生效" },
  { id: "model", label: "模型", caption: "下次对话" },
];

export function SettingsCategoryList() {
  const { category, setCategory } = useSettingsSession();
  const baseId = useId();
  return (
    <div className="flex flex-col">
      {CATEGORIES.map((item) => {
        const selected = category === item.id;
        const labelId = `${baseId}-${item.id}-label`;
        const captionId = `${baseId}-${item.id}-caption`;
        return (
          <button
            key={item.id}
            type="button"
            aria-labelledby={labelId}
            aria-describedby={captionId}
            className={`mino-list-row flex w-full flex-col items-start px-2 py-1.5 text-left ${
              selected ? "mino-selected" : ""
            }`}
            aria-current={selected ? "true" : undefined}
            onClick={() => setCategory(item.id)}
          >
            <span id={labelId} className="text-body text-fg">
              {item.label}
            </span>
            <span id={captionId} className={`text-caption ${selected ? "text-fg" : "text-muted"}`}>
              {item.caption}
            </span>
          </button>
        );
      })}
    </div>
  );
}
