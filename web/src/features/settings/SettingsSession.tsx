import { createContext, useContext, useRef, useState, type ReactNode } from "react";
import type { WorkspaceConfig } from "../../lib/api";

const IDLE =
  "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。";
const SAVED = "已保存。重启 mino 后生效。";
const PORT_ERROR = "端口须为 0 到 65535 的整数";

export type SettingsCategory = "preview" | "workspace";

export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
};

type SettingsSessionValue = {
  category: SettingsCategory;
  setCategory: (category: SettingsCategory) => void;
  name: string;
  port: string;
  host: string;
  ignoreText: string;
  editName: (value: string) => void;
  editPort: (value: string) => void;
  editHost: (value: string) => void;
  editIgnore: (value: string) => void;
  saving: boolean;
  status: string;
  save: () => Promise<void>;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
};

const SettingsSessionContext = createContext<SettingsSessionValue | null>(null);

export function useSettingsSession() {
  const value = useContext(SettingsSessionContext);
  if (!value) throw new Error("SettingsSession missing");
  return value;
}

export type SettingsSessionProps = {
  active: boolean;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
  onSave: (body: WorkspaceSave) => Promise<void>;
  children: ReactNode;
};

export function SettingsSession({
  active,
  workspace,
  loadError,
  onRetry,
  onSave,
  children,
}: SettingsSessionProps) {
  const [category, setCategory] = useState<SettingsCategory>("preview");
  const [name, setName] = useState("");
  const [port, setPort] = useState("");
  const [host, setHost] = useState("");
  const [ignoreText, setIgnoreText] = useState("");
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState(IDLE);
  const [editedSinceSnapshot, setEditedSinceSnapshot] = useState(false);
  const [seenActive, setSeenActive] = useState(active);
  const generation = useRef(0);
  const [appliedWorkspace, setAppliedWorkspace] = useState<WorkspaceConfig | null>(null);

  if (active !== seenActive) {
    setSeenActive(active);
    if (!active) {
      generation.current += 1;
      setCategory("preview");
      setName("");
      setPort("");
      setHost("");
      setIgnoreText("");
      setSaving(false);
      setStatus(IDLE);
      setEditedSinceSnapshot(false);
      setAppliedWorkspace(null);
    }
  }
  if (active && workspace && !editedSinceSnapshot && appliedWorkspace !== workspace) {
    setAppliedWorkspace(workspace);
    setName(workspace.name);
    setPort(String(workspace.port));
    setHost(workspace.host);
    setIgnoreText(workspace.ignore.join("\n"));
  }

  function edit(update: () => void) {
    setEditedSinceSnapshot(true);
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
    const generationAtStart = generation.current;
    setSaving(true);
    setEditedSinceSnapshot(false);
    setStatus(IDLE);
    try {
      await onSave({
        name: name.trim(),
        port: Number(portText),
        host: host.trim(),
        ignore,
      });
      if (generation.current !== generationAtStart) return;
      setStatus(SAVED);
    } catch (error) {
      if (generation.current !== generationAtStart) return;
      setEditedSinceSnapshot(true);
      setStatus(error instanceof Error ? error.message : "无法写入配置");
    } finally {
      if (generation.current === generationAtStart) setSaving(false);
    }
  }

  const value: SettingsSessionValue = {
    category,
    setCategory,
    name,
    port,
    host,
    ignoreText,
    editName: (next) => edit(() => setName(next)),
    editPort: (next) => edit(() => setPort(next)),
    editHost: (next) => edit(() => setHost(next)),
    editIgnore: (next) => edit(() => setIgnoreText(next)),
    saving,
    status,
    save,
    workspace,
    loadError,
    onRetry,
  };

  return <SettingsSessionContext.Provider value={value}>{children}</SettingsSessionContext.Provider>;
}
