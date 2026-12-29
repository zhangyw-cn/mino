import { createContext, useContext, useRef, useState, type ReactNode } from "react";
import type {
  IconState,
  LLMSaveBody,
  LLMSettings,
  WorkspaceConfig,
  WorkspaceIcon,
} from "../../lib/api";
import {
  ICON_TEXT_ERROR,
  iconDraftFromState,
  isIconTextValid,
  shuffleIconDraft,
  toWorkspaceIcon,
  type IconDraft,
} from "../icons/icon-draft";
import type { IconSettingsData } from "../icons/useWorkspaceIcon";
import { savePayload } from "./model-form";

const IDLE =
  "保存后图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。";
const SAVED =
  "已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。";
const PORT_ERROR = "端口须为 0 到 65535 的整数";
const FULLTEXT_FILE_ERROR = "单文件索引上限须为 65536 到 268435456 的整数";
const FULLTEXT_TOTAL_ERROR = "索引总量上限须为 1048576 到 4294967296 的整数";
const MODEL_IDLE = "保存后，下次对话即生效。";
const MODEL_SAVED = "已保存。下次对话即生效。";

export type SettingsCategory = "preview" | "workspace" | "model";

export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
  fulltextIndex: boolean;
  fulltextMaxFileBytes: number;
  fulltextMaxTotalBytes: number;
  icon?: WorkspaceIcon;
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
  fulltextIndex: boolean;
  fulltextMaxFileBytes: string;
  fulltextMaxTotalBytes: string;
  editFulltextIndex: (value: boolean) => void;
  editFulltextMaxFileBytes: (value: string) => void;
  editFulltextMaxTotalBytes: (value: string) => void;
  focusRequest: { category: SettingsCategory; field: string; nonce: number } | null;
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
  iconData: IconSettingsData;
  iconDraft: IconDraft;
  iconTextError: string | null;
  setIconAuto: () => void;
  setIconCustom: () => void;
  selectIconColor: (color: string) => void;
  selectIconGlyph: (glyph: string) => void;
  editIconText: (text: string) => void;
  shuffleIcon: () => void;
};

const SettingsSessionContext = createContext<SettingsSessionValue | null>(null);

export function useSettingsSession() {
  const value = useContext(SettingsSessionContext);
  if (!value) throw new Error("SettingsSession missing");
  return value;
}

export type SettingsSessionProps = {
  active: boolean;
  focusRequest?: { category: SettingsCategory; field: string; nonce: number } | null;
  workspace: WorkspaceConfig | null;
  loadError: string | null;
  onRetry: () => void;
  onSave: (body: WorkspaceSave) => Promise<void>;
  llm: LLMSettings | null;
  llmError: string | null;
  onLLMRetry: () => void;
  onSaveModel: (body: LLMSaveBody) => Promise<void>;
  iconData: IconSettingsData;
  children: ReactNode;
};

export function SettingsSession({
  active,
  focusRequest,
  workspace,
  loadError,
  onRetry,
  onSave,
  llm,
  llmError,
  onLLMRetry,
  onSaveModel,
  iconData,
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
  const [fulltextIndex, setFulltextIndex] = useState(false);
  const [fulltextMaxFileBytes, setFulltextMaxFileBytes] = useState("4194304");
  const [fulltextMaxTotalBytes, setFulltextMaxTotalBytes] = useState("209715200");
  const [iconDraft, setIconDraft] = useState<IconDraft>({ mode: "auto" });
  const [iconEdited, setIconEdited] = useState(false);
  const [appliedIcon, setAppliedIcon] = useState<IconState | null>(null);
  const seenFocus = useRef(0);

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
      setFulltextIndex(false);
      setFulltextMaxFileBytes("4194304");
      setFulltextMaxTotalBytes("209715200");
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
      setIconDraft({ mode: "auto" });
      setIconEdited(false);
      setAppliedIcon(null);
    }
  }
  if (active && workspace && !editedSinceSnapshot && appliedWorkspace !== workspace) {
    setAppliedWorkspace(workspace);
    setName(workspace.name);
    setPort(String(workspace.port));
    setHost(workspace.host);
    setIgnoreText(workspace.ignore.join("\n"));
    setFulltextIndex(workspace.fulltextIndex);
    setFulltextMaxFileBytes(String(workspace.fulltextMaxFileBytes));
    setFulltextMaxTotalBytes(String(workspace.fulltextMaxTotalBytes));
  }
  if (active && iconData.current && !iconEdited && appliedIcon !== iconData.current) {
    setAppliedIcon(iconData.current);
    setIconDraft(iconDraftFromState(iconData.current));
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
  if (active && focusRequest && focusRequest.nonce !== seenFocus.current) {
    seenFocus.current = focusRequest.nonce;
    setCategory(focusRequest.category);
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

  function editIcon(update: () => void) {
    setEditedSinceSnapshot(true);
    setIconEdited(true);
    update();
    setStatus(IDLE);
  }

  function setIconAuto() {
    editIcon(() => setIconDraft({ mode: "auto" }));
  }

  function setIconCustom() {
    editIcon(() => {
      if (iconDraft.mode === "custom") return;
      if (!iconData.current) return;
      setIconDraft({
        mode: "custom",
        color: iconData.current.color,
        mark: iconData.current.mark,
      });
    });
  }

  function selectIconColor(color: string) {
    editIcon(() => {
      const base = iconDraft.mode === "custom" ? iconDraft : iconData.current;
      if (!base) return;
      setIconDraft({ mode: "custom", color, mark: base.mark });
    });
  }

  function selectIconGlyph(glyph: string) {
    editIcon(() => {
      const base = iconDraft.mode === "custom" ? iconDraft : iconData.current;
      if (!base) return;
      setIconDraft({
        mode: "custom",
        color: base.color,
        mark: { kind: "glyph", value: glyph },
      });
    });
  }

  function editIconText(text: string) {
    editIcon(() => {
      const base = iconDraft.mode === "custom" ? iconDraft : iconData.current;
      if (!base) return;
      setIconDraft({
        mode: "custom",
        color: base.color,
        mark: { kind: "text", value: text },
      });
    });
  }

  function shuffleIcon() {
    editIcon(() => {
      if (!iconData.catalog) return;
      setIconDraft(shuffleIconDraft(iconDraft, iconData.catalog));
    });
  }

  const iconTextError =
    iconDraft.mode === "custom" &&
    iconDraft.mark.kind === "text" &&
    !isIconTextValid(iconDraft.mark.value)
      ? ICON_TEXT_ERROR
      : null;

  async function save() {
    const portText = port.trim();
    if (!/^\d+$/.test(portText) || Number(portText) > 65535) {
      setStatus(PORT_ERROR);
      return;
    }
    const fileText = fulltextMaxFileBytes.trim();
    const totalText = fulltextMaxTotalBytes.trim();
    if (!/^\d+$/.test(fileText) || Number(fileText) < 65536 || Number(fileText) > 268435456) {
      setStatus(FULLTEXT_FILE_ERROR);
      return;
    }
    if (!/^\d+$/.test(totalText) || Number(totalText) < 1048576 || Number(totalText) > 4294967296) {
      setStatus(FULLTEXT_TOTAL_ERROR);
      return;
    }
    if (iconTextError) return;
    const ignore = ignoreText
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line !== "");
    const generationAtStart = generation.current;
    setSaving(true);
    setEditedSinceSnapshot(false);
    setStatus(IDLE);
    try {
      const body: WorkspaceSave = {
        name: name.trim(),
        port: Number(portText),
        host: host.trim(),
        ignore,
        fulltextIndex,
        fulltextMaxFileBytes: Number(fileText),
        fulltextMaxTotalBytes: Number(totalText),
      };
      if (iconEdited) body.icon = toWorkspaceIcon(iconDraft);
      await onSave(body);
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
    setModelStatus(MODEL_IDLE);
    try {
      await onSaveModel(result.body);
      if (generation.current !== generationAtStart) return;
      setModelEdited(false);
      setModelStatus(MODEL_SAVED);
    } catch (error) {
      if (generation.current !== generationAtStart) return;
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
    fulltextIndex,
    fulltextMaxFileBytes,
    fulltextMaxTotalBytes,
    editFulltextIndex: (next) => edit(() => setFulltextIndex(next)),
    editFulltextMaxFileBytes: (next) => edit(() => setFulltextMaxFileBytes(next)),
    editFulltextMaxTotalBytes: (next) => edit(() => setFulltextMaxTotalBytes(next)),
    focusRequest: focusRequest ?? null,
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
    iconData,
    iconDraft,
    iconTextError,
    setIconAuto,
    setIconCustom,
    selectIconColor,
    selectIconGlyph,
    editIconText,
    shuffleIcon,
  };

  return <SettingsSessionContext.Provider value={value}>{children}</SettingsSessionContext.Provider>;
}
