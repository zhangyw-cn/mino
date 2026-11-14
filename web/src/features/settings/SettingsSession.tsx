import { createContext, useContext, useRef, useState, type ReactNode } from "react";
import type { LLMSaveBody, LLMSettings, WorkspaceConfig } from "../../lib/api";
import { savePayload } from "./model-form";

const IDLE =
  "重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。";
const SAVED = "已保存。重启 mino 后生效。";
const PORT_ERROR = "端口须为 0 到 65535 的整数";
const MODEL_IDLE = "保存后，下次对话即生效。";
const MODEL_SAVED = "已保存。下次对话即生效。";

export type SettingsCategory = "preview" | "workspace" | "model";

export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
};

type DraftRow = {
  key: string;
  id: string;
  name: string;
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
  llm: LLMSettings | null;
  llmError: string | null;
  onLLMRetry: () => void;
  displayName: string;
  baseUrl: string;
  protocol: string;
  keyInput: string;
  clearKey: boolean;
  keyConfigured: boolean;
  modelRows: DraftRow[];
  defaultModelIndex: number;
  editDisplayName: (value: string) => void;
  editBaseUrl: (value: string) => void;
  editProtocol: (value: string) => void;
  editKey: (value: string) => void;
  clearStoredKey: () => void;
  editModelId: (index: number, value: string) => void;
  editModelName: (index: number, value: string) => void;
  addModel: () => void;
  deleteModel: (index: number) => void;
  selectDefaultModel: (index: number) => void;
  modelSaving: boolean;
  modelStatus: string;
  saveModel: () => Promise<void>;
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
  llm: LLMSettings | null;
  llmError: string | null;
  onLLMRetry: () => void;
  onSaveModel: (body: LLMSaveBody) => Promise<void>;
  children: ReactNode;
};

export function SettingsSession({
  active,
  workspace,
  loadError,
  onRetry,
  onSave,
  llm,
  llmError,
  onLLMRetry,
  onSaveModel,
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
  const [displayName, setDisplayName] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [protocol, setProtocol] = useState("openai-completions");
  const [keyInput, setKeyInput] = useState("");
  const [clearKey, setClearKey] = useState(false);
  const [keyConfigured, setKeyConfigured] = useState(false);
  const [modelRows, setModelRows] = useState<DraftRow[]>([]);
  const [defaultModelIndex, setDefaultModelIndex] = useState(-1);
  const [modelSaving, setModelSaving] = useState(false);
  const [modelStatus, setModelStatus] = useState(MODEL_IDLE);
  const [modelEdited, setModelEdited] = useState(false);
  const [appliedLLM, setAppliedLLM] = useState<LLMSettings | null>(null);
  const rowKey = useRef(0);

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
      setDisplayName("");
      setBaseUrl("");
      setProtocol("openai-completions");
      setKeyInput("");
      setClearKey(false);
      setKeyConfigured(false);
      setModelRows([]);
      setDefaultModelIndex(-1);
      setModelSaving(false);
      setModelStatus(MODEL_IDLE);
      setModelEdited(false);
      setAppliedLLM(null);
    }
  }
  if (active && workspace && !editedSinceSnapshot && appliedWorkspace !== workspace) {
    setAppliedWorkspace(workspace);
    setName(workspace.name);
    setPort(String(workspace.port));
    setHost(workspace.host);
    setIgnoreText(workspace.ignore.join("\n"));
  }
  if (active && llm && !modelEdited && appliedLLM !== llm) {
    const models = Array.isArray(llm.models) ? llm.models : [];
    setAppliedLLM(llm);
    setDisplayName(llm.displayName);
    setBaseUrl(llm.baseUrl);
    setProtocol(llm.protocol || "openai-completions");
    setKeyInput("");
    setClearKey(false);
    setKeyConfigured(llm.keyConfigured);
    setModelRows(
      models.map((model, index) => ({
        key: `saved:${index}:${model.id}`,
        id: model.id,
        name: model.name,
      })),
    );
    setDefaultModelIndex(models.findIndex((model) => model.id === llm.defaultModel));
  }

  function edit(update: () => void) {
    setEditedSinceSnapshot(true);
    update();
    setStatus(IDLE);
  }

  function editModel(update: () => void) {
    setModelEdited(true);
    update();
    setModelStatus(MODEL_IDLE);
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

  async function saveModel() {
    const result = savePayload({
      displayName,
      baseUrl,
      protocol,
      keyInput,
      clearKey,
      rows: modelRows.map((row) => ({ id: row.id, name: row.name })),
      defaultIndex: defaultModelIndex,
    });
    if ("error" in result) {
      setModelStatus(result.error);
      return;
    }
    const generationAtStart = generation.current;
    setModelSaving(true);
    setModelEdited(false);
    setModelStatus(MODEL_IDLE);
    try {
      await onSaveModel(result.body);
      if (generation.current !== generationAtStart) return;
      setModelStatus(MODEL_SAVED);
    } catch (error) {
      if (generation.current !== generationAtStart) return;
      setModelEdited(true);
      setModelStatus(error instanceof Error ? error.message : "无法写入配置");
    } finally {
      if (generation.current === generationAtStart) setModelSaving(false);
    }
  }

  function editModelId(index: number, value: string) {
    editModel(() => {
      setModelRows((prev) => prev.map((row, i) => (i === index ? { ...row, id: value } : row)));
    });
  }

  function editModelName(index: number, value: string) {
    editModel(() => {
      setModelRows((prev) => prev.map((row, i) => (i === index ? { ...row, name: value } : row)));
    });
  }

  function addModel() {
    const selectFirst = modelRows.length === 0;
    rowKey.current += 1;
    const row = { key: `new:${rowKey.current}`, id: "", name: "" };
    editModel(() => {
      setModelRows((prev) => [...prev, row]);
      if (selectFirst) setDefaultModelIndex(0);
    });
  }

  function deleteModel(index: number) {
    const nextDefault =
      modelRows.length - 1 === 0
        ? -1
        : defaultModelIndex === index
          ? 0
          : defaultModelIndex > index
            ? defaultModelIndex - 1
            : defaultModelIndex;
    editModel(() => {
      setModelRows((prev) => prev.filter((_, i) => i !== index));
      setDefaultModelIndex(nextDefault);
    });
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
    llm,
    llmError,
    onLLMRetry,
    displayName,
    baseUrl,
    protocol,
    keyInput,
    clearKey,
    keyConfigured,
    modelRows,
    defaultModelIndex,
    editDisplayName: (next) => editModel(() => setDisplayName(next)),
    editBaseUrl: (next) => editModel(() => setBaseUrl(next)),
    editProtocol: (next) => editModel(() => setProtocol(next)),
    editKey: (next) => editModel(() => setKeyInput(next)),
    clearStoredKey: () => editModel(() => setClearKey(true)),
    editModelId,
    editModelName,
    addModel,
    deleteModel,
    selectDefaultModel: (index) => editModel(() => setDefaultModelIndex(index)),
    modelSaving,
    modelStatus,
    saveModel,
  };

  return <SettingsSessionContext.Provider value={value}>{children}</SettingsSessionContext.Provider>;
}
