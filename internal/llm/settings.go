package llm

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/BurntSushi/toml"
)

const (
	ProtocolOpenAI    = "openai-completions"
	ProtocolAnthropic = "anthropic-messages"
)

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Settings struct {
	DisplayName   string
	BaseURL       string
	Protocol      string
	KeyConfigured bool
	DefaultModel  string
	Models        []Model
}

type Snapshot struct {
	BaseURL      string
	Protocol     string
	Key          string
	DefaultModel string
	Models       []Model
}

type KeyOp int

const (
	KeyKeep KeyOp = iota
	KeyReplace
	KeyClear
)

type SaveRequest struct {
	DisplayName  string
	BaseURL      string
	Protocol     string
	DefaultModel string
	Key          string
	Models       []Model
	KeyOp        KeyOp
}

// storeMu guards .mino/llm.toml and .mino/llm-key. Hold it only around reads and writes.
var storeMu sync.Mutex

// renameLLMTOML replaces os.Rename when committing llm.toml. It stays nil outside tests.
var renameLLMTOML func(oldpath, newpath string) error

type storedModel struct {
	ID   string `toml:"id"`
	Name string `toml:"name"`
}

type storedSettings struct {
	DisplayName  string        `toml:"display_name"`
	BaseURL      string        `toml:"base_url"`
	Protocol     string        `toml:"protocol"`
	DefaultModel string        `toml:"default_model"`
	Models       []storedModel `toml:"models"`
}

func LoadSettings(root string) (Settings, error) {
	stored, _, configured, err := readStoredLocked(root)
	if err != nil {
		return Settings{}, &Error{Status: 500, Message: "无法读取模型配置"}
	}
	return settingsFrom(stored, configured), nil
}

func SaveSettings(root string, req SaveRequest) (Settings, error) {
	name := strings.TrimSpace(req.DisplayName)
	if name == "" {
		return Settings{}, &Error{Status: 400, Message: "显示名不能为空"}
	}
	baseURL, emptyURL, validURL := classifyURL(req.BaseURL)
	if emptyURL || !validURL {
		return Settings{}, &Error{Status: 400, Message: "API 地址无效"}
	}
	if req.Protocol != ProtocolOpenAI && req.Protocol != ProtocolAnthropic {
		return Settings{}, &Error{Status: 400, Message: "协议无效"}
	}
	models, apiErr := normalizeModels(req.Models)
	if apiErr != nil {
		return Settings{}, apiErr
	}
	def := strings.TrimSpace(req.DefaultModel)
	if apiErr := validateDefaultForSave(models, def); apiErr != nil {
		return Settings{}, apiErr
	}
	stored := storedSettings{
		DisplayName:  name,
		BaseURL:      baseURL,
		Protocol:     req.Protocol,
		DefaultModel: def,
		Models:       toStoredModels(models),
	}

	storeMu.Lock()
	defer storeMu.Unlock()

	_, _, configured, err := readStored(root)
	if err != nil {
		return Settings{}, &Error{Status: 500, Message: "无法读取模型配置"}
	}
	op := req.KeyOp
	if op == KeyReplace && strings.TrimSpace(req.Key) == "" {
		op = KeyKeep
	}
	if op == KeyKeep {
		if err := chmodKey(root); err != nil {
			return Settings{}, &Error{Status: 500, Message: "无法写入配置"}
		}
		if err := writeTOML(root, stored); err != nil {
			return Settings{}, &Error{Status: 500, Message: "无法写入配置"}
		}
		return settingsFrom(stored, configured), nil
	}

	saved, err := rememberKey(root)
	if err != nil {
		return Settings{}, &Error{Status: 500, Message: "无法读取模型配置"}
	}
	tmpName, err := stageTOML(root, stored)
	if err != nil {
		return Settings{}, &Error{Status: 500, Message: "无法写入配置"}
	}
	if err := applyKey(root, op, req.Key); err != nil {
		_ = restoreKey(root, saved)
		_ = os.Remove(tmpName)
		return Settings{}, &Error{Status: 500, Message: "无法写入配置"}
	}
	if op == KeyClear {
		configured = false
	} else {
		configured = true
	}
	final := filepath.Join(root, ".mino", "llm.toml")
	if err := renameFile(tmpName, final); err != nil {
		_ = restoreKey(root, saved)
		_ = os.Remove(tmpName)
		return Settings{}, &Error{Status: 500, Message: "无法写入配置"}
	}
	return settingsFrom(stored, configured), nil
}

func ReadSnapshot(root string) (Snapshot, *Error) {
	stored, key, configured, err := readStoredLocked(root)
	if err != nil {
		return Snapshot{}, &Error{Status: 500, Message: "无法读取模型配置"}
	}
	baseURL, emptyURL, validURL := classifyURL(stored.BaseURL)
	if emptyURL {
		return Snapshot{}, &Error{Status: 400, Message: "尚未填写 API 地址"}
	}
	if !validURL {
		return Snapshot{}, &Error{Status: 400, Message: "API 地址无效"}
	}
	if stored.Protocol != ProtocolOpenAI && stored.Protocol != ProtocolAnthropic {
		return Snapshot{}, &Error{Status: 400, Message: "协议无效"}
	}
	models, apiErr := normalizeModels(fromStoredModels(stored.Models))
	if apiErr != nil {
		return Snapshot{}, apiErr
	}
	if !configured {
		return Snapshot{}, &Error{Status: 400, Message: "尚未填写 API 密钥"}
	}
	def := strings.TrimSpace(stored.DefaultModel)
	if def == "" {
		return Snapshot{}, &Error{Status: 400, Message: "尚未设置默认模型"}
	}
	if !hasModelID(models, def) {
		return Snapshot{}, &Error{Status: 400, Message: "默认模型无效"}
	}
	return Snapshot{
		BaseURL:      baseURL,
		Protocol:     stored.Protocol,
		Key:          key,
		DefaultModel: def,
		Models:       models,
	}, nil
}

func readStoredLocked(root string) (storedSettings, string, bool, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	return readStored(root)
}

func readStored(root string) (storedSettings, string, bool, error) {
	path := filepath.Join(root, ".mino", "llm.toml")
	data, err := os.ReadFile(path)
	var stored storedSettings
	if err != nil {
		if !os.IsNotExist(err) {
			return storedSettings{}, "", false, err
		}
		stored.Protocol = ProtocolOpenAI
		stored.Models = []storedModel{}
	} else if err := toml.Unmarshal(data, &stored); err != nil {
		return storedSettings{}, "", false, err
	} else if stored.Models == nil {
		stored.Models = []storedModel{}
	}
	key, configured, err := readKey(root)
	if err != nil {
		return storedSettings{}, "", false, err
	}
	return stored, key, configured, nil
}

func readKey(root string) (string, bool, error) {
	data, err := os.ReadFile(filepath.Join(root, ".mino", "llm-key"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", false, nil
	}
	return key, true, nil
}

func writeKey(root, key string) error {
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "llm-key")
	if err := os.WriteFile(path, []byte(key), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func chmodKey(root string) error {
	err := os.Chmod(filepath.Join(root, ".mino", "llm-key"), 0o600)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func removeKey(root string) error {
	err := os.Remove(filepath.Join(root, ".mino", "llm-key"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

type keyBackup struct {
	data    []byte
	mode    os.FileMode
	existed bool
}

func rememberKey(root string) (keyBackup, error) {
	path := filepath.Join(root, ".mino", "llm-key")
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return keyBackup{}, nil
		}
		return keyBackup{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return keyBackup{}, err
	}
	return keyBackup{data: data, mode: info.Mode().Perm(), existed: true}, nil
}

func restoreKey(root string, saved keyBackup) error {
	path := filepath.Join(root, ".mino", "llm-key")
	if !saved.existed {
		err := os.Remove(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.WriteFile(path, saved.data, saved.mode); err != nil {
		return err
	}
	return os.Chmod(path, saved.mode)
}

func applyKey(root string, op KeyOp, key string) error {
	switch op {
	case KeyClear:
		return removeKey(root)
	case KeyReplace:
		return writeKey(root, strings.TrimSpace(key))
	default:
		return chmodKey(root)
	}
}

func writeTOML(root string, stored storedSettings) error {
	tmpName, err := stageTOML(root, stored)
	if err != nil {
		return err
	}
	final := filepath.Join(root, ".mino", "llm.toml")
	if err := renameFile(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func stageTOML(root string, stored storedSettings) (string, error) {
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if stored.Models == nil {
		stored.Models = []storedModel{}
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(stored); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".llm-*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return tmpName, nil
}

func renameFile(oldpath, newpath string) error {
	if renameLLMTOML != nil {
		return renameLLMTOML(oldpath, newpath)
	}
	return os.Rename(oldpath, newpath)
}

func classifyURL(raw string) (normalized string, empty bool, valid bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, "/")
	if s == "" {
		return "", true, false
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false, false
	}
	return s, false, true
}

func normalizeModels(models []Model) ([]Model, *Error) {
	out := make([]Model, len(models))
	for i, m := range models {
		id := strings.TrimSpace(m.ID)
		if id == "" || strings.ContainsFunc(id, unicode.IsSpace) {
			return nil, &Error{Status: 400, Message: "模型 ID 无效"}
		}
		out[i].ID = id
	}
	for i, m := range models {
		name := strings.TrimSpace(m.Name)
		if name == "" {
			return nil, &Error{Status: 400, Message: "模型名称不能为空"}
		}
		out[i].Name = name
	}
	seen := make(map[string]struct{}, len(out))
	for _, m := range out {
		if _, ok := seen[m.ID]; ok {
			return nil, &Error{Status: 400, Message: "模型 ID 不能重复"}
		}
		seen[m.ID] = struct{}{}
	}
	return out, nil
}

func validateDefaultForSave(models []Model, def string) *Error {
	if def == "" {
		if len(models) == 0 {
			return nil
		}
		return &Error{Status: 400, Message: "默认模型无效"}
	}
	if !hasModelID(models, def) {
		return &Error{Status: 400, Message: "默认模型无效"}
	}
	return nil
}

func hasModelID(models []Model, id string) bool {
	for _, m := range models {
		if m.ID == id {
			return true
		}
	}
	return false
}

func settingsFrom(stored storedSettings, configured bool) Settings {
	return Settings{
		DisplayName:   stored.DisplayName,
		BaseURL:       stored.BaseURL,
		Protocol:      stored.Protocol,
		KeyConfigured: configured,
		DefaultModel:  stored.DefaultModel,
		Models:        fromStoredModels(stored.Models),
	}
}

func toStoredModels(models []Model) []storedModel {
	out := make([]storedModel, len(models))
	for i, m := range models {
		out[i] = storedModel{ID: m.ID, Name: m.Name}
	}
	return out
}

func fromStoredModels(models []storedModel) []Model {
	out := make([]Model, len(models))
	for i, m := range models {
		out[i] = Model{ID: m.ID, Name: m.Name}
	}
	return out
}
