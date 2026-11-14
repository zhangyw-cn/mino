import { useSettingsSession, type SettingsCategory } from "./SettingsSession";

const CATEGORIES: { id: SettingsCategory; label: string }[] = [
  { id: "preview", label: "预览" },
  { id: "workspace", label: "工作区" },
  { id: "model", label: "模型" },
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
            className={`mino-list-row flex h-row w-full items-center px-2 text-left text-body text-fg ${
              selected ? "mino-selected" : ""
            }`}
            aria-current={selected ? "true" : undefined}
            onClick={() => setCategory(item.id)}
          >
            {item.label}
          </button>
        );
      })}
    </div>
  );
}
